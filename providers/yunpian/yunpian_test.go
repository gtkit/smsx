package yunpian

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	smsprovider "github.com/gtkit/smsx"
)

type fakeDoer struct {
	req  *http.Request
	body string
	resp *http.Response
	err  error
}

func (f *fakeDoer) Do(req *http.Request) (*http.Response, error) {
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

func TestClientSendBuildsYunpianRequest(t *testing.T) {
	fake := &fakeDoer{
		resp: &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader(`{"code":0,"msg":"OK","detail":"accepted"}`)),
		},
	}

	client, err := Builder{
		NewClient: func(cfg Config) (requestDoer, error) {
			return fake, nil
		},
	}.Build(Config{
		APIKey:  "api-key",
		BaseURL: "https://sms.yunpian.com/v2/sms/tpl_single_send.json",
		Templates: map[string]Template{
			"login_code": {
				ID: 1001,
				VarMapping: map[string]string{
					"#code#": "code",
					"#min#":  "minutes",
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("Build returned error: %v", err)
	}

	err = client.Send(t.Context(), "13800000000", "login_code", map[string]string{
		"code":    "123456",
		"minutes": "5",
	})
	if err != nil {
		t.Fatalf("Send returned error: %v", err)
	}

	if fake.req == nil {
		t.Fatal("expected request to be captured")
	}
	if fake.req.Method != http.MethodPost {
		t.Fatalf("expected POST, got %s", fake.req.Method)
	}
	if !strings.Contains(fake.body, "apikey=api-key") {
		t.Fatalf("expected api key in body, got %q", fake.body)
	}
	if !strings.Contains(fake.body, "mobile=13800000000") {
		t.Fatalf("expected mobile in body, got %q", fake.body)
	}
	if !strings.Contains(fake.body, "tpl_id=1001") {
		t.Fatalf("expected tpl_id in body, got %q", fake.body)
	}
	if !strings.Contains(fake.body, "tpl_value=") {
		t.Fatalf("expected tpl_value in body, got %q", fake.body)
	}
}

func TestClientSendRejectsMissingMappedParam(t *testing.T) {
	client, err := Builder{
		NewClient: func(cfg Config) (requestDoer, error) {
			return &fakeDoer{}, nil
		},
	}.Build(Config{
		APIKey: "api-key",
		Templates: map[string]Template{
			"login_code": {
				ID: 1001,
				VarMapping: map[string]string{
					"#code#": "code",
					"#min#":  "minutes",
				},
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
			Body:       io.NopCloser(strings.NewReader(`{"code":2,"msg":"参数错误","detail":"tpl_id invalid"}`)),
		},
	}

	client, err := Builder{
		NewClient: func(cfg Config) (requestDoer, error) {
			return fake, nil
		},
	}.Build(Config{
		APIKey: "api-key",
		Templates: map[string]Template{
			"login_code": {
				ID: 1001,
				VarMapping: map[string]string{
					"#code#": "code",
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("Build returned error: %v", err)
	}

	err = client.Send(t.Context(), "13800000000", "login_code", map[string]string{"code": "123456"})
	if !errors.Is(err, smsprovider.ErrSendFailed) {
		t.Fatalf("expected ErrSendFailed, got %v", err)
	}
}
