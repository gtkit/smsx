package huawei

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	jsonv2 "github.com/gtkit/json/v2"
	smsprovider "github.com/gtkit/smsx"
)

type fakeDoer struct {
	req      *http.Request
	body     string
	resp     *http.Response
	err      error
	doCalled int
}

func (f *fakeDoer) Do(req *http.Request) (*http.Response, error) {
	f.doCalled++
	f.req = req
	if req.Body != nil {
		data, _ := io.ReadAll(req.Body)
		f.body = string(data)
		req.Body = io.NopCloser(strings.NewReader(f.body))
	}
	return f.resp, f.err
}

func TestBuilderBuildRejectsWrongConfigType(t *testing.T) {
	_, err := Builder{}.Build(struct{}{})
	if !errors.Is(err, smsprovider.ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig, got %v", err)
	}
}

func TestClientSendBuildsHuaweiRequest(t *testing.T) {
	fake := &fakeDoer{
		resp: &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(`{"code":"000000","description":"success","result":[{"smsMsgId":"1","originTo":"13800000000","createTime":"2026-04-17T15:00:00Z","from":"1069","status":"000000"}]}`)),
		},
	}

	client, err := Builder{
		NewClient: func(cfg Config) (requestDoer, error) {
			return fake, nil
		},
		Now: func() string { return "2026-04-17T15:04:05Z" },
		Nonce: func() string {
			return "nonce-123"
		},
	}.Build(Config{
		AppKey:    "app-key",
		AppSecret: "app-secret",
		Endpoint:  "https://smsapi.example.com/sms/batchSendSms/v1",
		Templates: map[string]Template{
			"login_code": {
				ID:         "tpl-123",
				Channel:    "1069000000",
				ParamOrder: []string{"code", "minutes"},
			},
		},
	})
	if err != nil {
		t.Fatalf("Build returned error: %v", err)
	}

	if err := client.Send(t.Context(), "13800000000", "login_code", map[string]string{
		"code":    "123456",
		"minutes": "5",
	}); err != nil {
		t.Fatalf("Send returned error: %v", err)
	}

	if fake.req == nil {
		t.Fatal("expected request to be captured")
	}
	if fake.req.Method != http.MethodPost {
		t.Fatalf("expected POST, got %s", fake.req.Method)
	}
	if got := fake.req.Header.Get("Authorization"); got != wsseAuthorizationHeader {
		t.Fatalf("unexpected Authorization header: %q", got)
	}
	if got := fake.req.Header.Get("X-WSSE"); got == "" {
		t.Fatal("expected X-WSSE header to be set")
	}
	if !strings.Contains(fake.body, "from=1069000000") {
		t.Fatalf("expected channel in body, got %q", fake.body)
	}
	if !strings.Contains(fake.body, "to=13800000000") {
		t.Fatalf("expected recipient in body, got %q", fake.body)
	}
	if !strings.Contains(fake.body, "templateId=tpl-123") {
		t.Fatalf("expected template id in body, got %q", fake.body)
	}
	wantParas, err := jsonv2.Marshal([]string{"123456", "5"})
	if err != nil {
		t.Fatalf("Marshal returned error: %v", err)
	}
	if !strings.Contains(fake.body, "templateParas=") || !strings.Contains(fake.body, "%5B%22123456%22%2C%225%22%5D") {
		t.Fatalf("expected ordered template parameters in body, got %q (want %s)", fake.body, string(wantParas))
	}
}

func TestClientSendReturnsTemplateNotFound(t *testing.T) {
	client, err := Builder{
		NewClient: func(cfg Config) (requestDoer, error) {
			return &fakeDoer{}, nil
		},
	}.Build(Config{
		AppKey:    "app-key",
		AppSecret: "app-secret",
		Templates: map[string]Template{},
	})
	if err != nil {
		t.Fatalf("Build returned error: %v", err)
	}

	err = client.Send(t.Context(), "13800000000", "missing", map[string]string{"code": "123456"})
	if !errors.Is(err, smsprovider.ErrTemplateNotFound) {
		t.Fatalf("expected ErrTemplateNotFound, got %v", err)
	}
}

func TestClientSendRejectsMissingOrderedParam(t *testing.T) {
	client, err := Builder{
		NewClient: func(cfg Config) (requestDoer, error) {
			return &fakeDoer{}, nil
		},
	}.Build(Config{
		AppKey:    "app-key",
		AppSecret: "app-secret",
		Templates: map[string]Template{
			"login_code": {
				ID:         "tpl-123",
				Channel:    "1069000000",
				ParamOrder: []string{"code", "minutes"},
			},
		},
	})
	if err != nil {
		t.Fatalf("Build returned error: %v", err)
	}

	err = client.Send(t.Context(), "13800000000", "login_code", map[string]string{"code": "123456"})
	if !errors.Is(err, smsprovider.ErrInvalidArgument) {
		t.Fatalf("expected ErrInvalidArgument, got %v", err)
	}
}

func TestClientSendWrapsProviderFailure(t *testing.T) {
	fake := &fakeDoer{
		resp: &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(`{"code":"E000001","description":"failed","result":[]}`)),
		},
	}

	client, err := Builder{
		NewClient: func(cfg Config) (requestDoer, error) {
			return fake, nil
		},
	}.Build(Config{
		AppKey:    "app-key",
		AppSecret: "app-secret",
		Templates: map[string]Template{
			"login_code": {
				ID:      "tpl-123",
				Channel: "1069000000",
			},
		},
	})
	if err != nil {
		t.Fatalf("Build returned error: %v", err)
	}

	err = client.Send(t.Context(), "13800000000", "login_code", nil)
	if !errors.Is(err, smsprovider.ErrSendFailed) {
		t.Fatalf("expected ErrSendFailed, got %v", err)
	}
}

func TestClientSendRejectsFailedResultStatus(t *testing.T) {
	fake := &fakeDoer{
		resp: &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(`{"code":"000000","description":"success","result":[{"status":"E000001"}]}`)),
		},
	}

	client, err := Builder{
		NewClient: func(cfg Config) (requestDoer, error) {
			return fake, nil
		},
	}.Build(Config{
		AppKey:    "app-key",
		AppSecret: "app-secret",
		Templates: map[string]Template{
			"login_code": {
				ID:      "tpl-123",
				Channel: "1069000000",
			},
		},
	})
	if err != nil {
		t.Fatalf("Build returned error: %v", err)
	}

	err = client.Send(t.Context(), "13800000000", "login_code", nil)
	if !errors.Is(err, smsprovider.ErrSendFailed) {
		t.Fatalf("expected ErrSendFailed, got %v", err)
	}
}
