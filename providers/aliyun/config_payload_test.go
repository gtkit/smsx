package aliyun

import (
	"errors"
	"reflect"
	"testing"

	alisms "github.com/alibabacloud-go/dysmsapi-20170525/v5/client"
	smsprovider "github.com/gtkit/smsx"
)

// TestToConfigAcceptsAgnosticPayload checks that a caller can configure this provider
// without importing this package: the payload below is plain data, of the shape a service
// would read from its own config file.
func TestToConfigAcceptsAgnosticPayload(t *testing.T) {
	payload := map[string]any{
		"access_key_id":     "id",
		"access_key_secret": "secret",
		"region_id":         "cn-hangzhou",
		"default_sign_name": "ACME",
		"templates": map[string]any{
			"alert": map[string]any{"code": "SMS_1", "sign_name": "ACME"},
		},
	}

	got, err := toConfig(payload)
	if err != nil {
		t.Fatalf("toConfig returned error for an agnostic payload: %v", err)
	}
	want := Config{
		AccessKeyID:     "id",
		AccessKeySecret: "secret",
		RegionID:        "cn-hangzhou",
		DefaultSignName: "ACME",
		Templates:       map[string]Template{"alert": {Code: "SMS_1", SignName: "ACME"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("toConfig = %+v, want %+v", got, want)
	}
}

// TestBuildFromPayloadSends is the end-to-end form of the claim this capability makes:
// a config carried as plain data all the way through Build produces a client that sends
// the same request a typed config would.
func TestBuildFromPayloadSends(t *testing.T) {
	fake := &fakeSendAPI{
		response: &alisms.SendSmsResponse{
			Body: &alisms.SendSmsResponseBody{
				Code:    stringPtr("OK"),
				Message: stringPtr("OK"),
			},
		},
	}

	client, err := Builder{
		NewClient: func(cfg Config) (sendAPI, error) { return fake, nil },
	}.Build(map[string]any{
		"access_key_id":     "ak",
		"access_key_secret": "sk",
		"region_id":         "cn-hangzhou",
		"default_sign_name": "ACME",
		"templates": map[string]any{
			"login_code": map[string]any{"code": "SMS_123456"},
		},
	})
	if err != nil {
		t.Fatalf("Build returned error for an agnostic payload: %v", err)
	}

	if err := client.Send(t.Context(), "13800000000", "login_code", map[string]string{"code": "123456"}); err != nil {
		t.Fatalf("Send returned error: %v", err)
	}

	if fake.request == nil {
		t.Fatal("expected request to be captured")
	}
	if fake.request.TemplateCode == nil || *fake.request.TemplateCode != "SMS_123456" {
		t.Fatalf("unexpected template code: %+v", fake.request.TemplateCode)
	}
	if fake.request.SignName == nil || *fake.request.SignName != "ACME" {
		t.Fatalf("unexpected sign name: %+v", fake.request.SignName)
	}
}

func TestToConfigRejectsUnknownPayloadKey(t *testing.T) {
	_, err := toConfig(map[string]any{"definitely_not_a_field": "x"})
	if !errors.Is(err, smsprovider.ErrInvalidConfig) {
		t.Fatalf("error = %v, want ErrInvalidConfig", err)
	}
}
