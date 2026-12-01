package baidu

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"

	"github.com/baidubce/bce-sdk-go/bce"
	smsprovider "github.com/gtkit/smsx"
)

func TestBaiduSendCancelsHTTPRequest(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name string
		want error
	}{
		{name: "cancel", want: context.Canceled},
		{name: "deadline", want: context.DeadlineExceeded},
	} {
		t.Run(test.name, func(t *testing.T) {
			started := make(chan struct{}, 1)
			stopped := make(chan struct{}, 1)
			release := make(chan struct{})
			server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if _, err := io.Copy(io.Discard, r.Body); err != nil {
					t.Error(err)
					return
				}
				started <- struct{}{}
				select {
				case <-r.Context().Done():
					stopped <- struct{}{}
				case <-release:
					if _, err := io.WriteString(w, `{"code":"1000","data":[{"code":"1000"}]}`); err != nil {
						t.Error(err)
					}
				}
			}))
			server.Start()
			t.Cleanup(server.Close)
			defer close(release)

			client, err := (Builder{}).Build(Config{
				AccessKeyID:     "test-id",
				SecretAccessKey: "test-secret",
				Endpoint:        server.URL,
				Templates:       map[string]Template{"login": {ID: "template", SignatureID: "signature"}},
			})
			if err != nil {
				t.Fatal(err)
			}
			guard, stop := context.WithTimeout(t.Context(), 6*time.Second)
			defer stop()
			var ctx context.Context
			var cancel context.CancelFunc
			if test.want == context.DeadlineExceeded {
				ctx, cancel = context.WithTimeout(guard, 2*time.Second)
			} else {
				ctx, cancel = context.WithCancel(guard)
			}
			defer cancel()
			done := make(chan error, 1)
			go func() {
				done <- client.Send(ctx, "13800000000", "login", nil)
			}()
			select {
			case <-started:
			case err := <-done:
				t.Fatalf("Send returned before the HTTP request started: %v", err)
			case <-guard.Done():
				t.Fatal("HTTP request did not start")
			}
			if test.want == context.Canceled {
				cancel()
			}
			select {
			case err := <-done:
				if !errors.Is(err, smsprovider.ErrSendFailed) || !errors.Is(err, test.want) {
					t.Errorf("Send error = %v, want ErrSendFailed and %v", err, test.want)
				}
			case <-guard.Done():
				t.Fatal("Send did not stop")
			}
			select {
			case <-stopped:
			case <-guard.Done():
				t.Fatal("server did not observe HTTP cancellation")
			}
		})
	}
}

func TestBaiduRetryWaitStopsOnCancel(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		policy := requestRetryPolicy{RetryPolicy: bce.NewBackOffRetryPolicy(2, 30_000, 30_000), ctx: ctx}
		if !policy.ShouldRetry(nil, 0) {
			t.Fatal("active context disabled SDK retries")
		}
		result := make(chan time.Duration, 1)
		start := time.Now()
		go func() {
			result <- policy.GetDelayBeforeNextRetryInMillis(nil, 0)
		}()
		synctest.Wait()
		select {
		case <-result:
			t.Fatal("retry wait ended early")
		default:
		}
		cancel()
		if delay := <-result; delay != 0 || time.Since(start) != 0 {
			t.Fatalf("retry wait continued after cancellation: delay=%v elapsed=%v", delay, time.Since(start))
		}
		if policy.ShouldRetry(nil, 0) {
			t.Error("canceled context allowed SDK retry")
		}
	})
}
