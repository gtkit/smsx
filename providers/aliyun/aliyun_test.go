package aliyun

import (
	"context"
	"errors"
	"testing"

	alisms "github.com/alibabacloud-go/dysmsapi-20170525/v5/client"
	"github.com/alibabacloud-go/tea/dara"
	jsonv2 "github.com/gtkit/json/v2"
	smsprovider "github.com/gtkit/smsx"
)

type fakeSendAPI struct {
	request  *alisms.SendSmsRequest
	response *alisms.SendSmsResponse
	err      error
}

func (f *fakeSendAPI) SendSmsWithContext(ctx context.Context, request *alisms.SendSmsRequest, runtime *dara.RuntimeOptions) (*alisms.SendSmsResponse, error) {
	f.request = request
	return f.response, f.err
}

func TestBuilderBuildRejectsWrongConfigType(t *testing.T) {
	_, err := Builder{}.Build(struct{}{})
	if !errors.Is(err, smsprovider.ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig, got %v", err)
	}
}

func TestClientSendBuildsAliyunRequest(t *testing.T) {
	fake := &fakeSendAPI{
		response: &alisms.SendSmsResponse{
			Body: &alisms.SendSmsResponseBody{
				Code:    stringPtr("OK"),
				Message: stringPtr("OK"),
			},
		},
	}

	client, err := Builder{
		NewClient: func(cfg Config) (sendAPI, error) {
			return fake, nil
		},
	}.Build(Config{
		AccessKeyID:     "ak",
		AccessKeySecret: "sk",
		RegionID:        "cn-hangzhou",
		DefaultSignName: "ACME",
		Templates: map[string]Template{
			"login_code": {
				Code: "SMS_123456",
			},
		},
	})
	if err != nil {
		t.Fatalf("Build returned error: %v", err)
	}

	err = client.Send(t.Context(), "13800000000", "login_code", map[string]string{"code": "123456"})
	if err != nil {
		t.Fatalf("Send returned error: %v", err)
	}

	if fake.request == nil {
		t.Fatal("expected request to be captured")
	}
	if fake.request.PhoneNumbers == nil || *fake.request.PhoneNumbers != "13800000000" {
		t.Fatalf("unexpected phone numbers: %+v", fake.request.PhoneNumbers)
	}
	if fake.request.TemplateCode == nil || *fake.request.TemplateCode != "SMS_123456" {
		t.Fatalf("unexpected template code: %+v", fake.request.TemplateCode)
	}
	if fake.request.SignName == nil || *fake.request.SignName != "ACME" {
		t.Fatalf("unexpected sign name: %+v", fake.request.SignName)
	}

	var params map[string]string
	if err := jsonv2.Unmarshal([]byte(*fake.request.TemplateParam), &params); err != nil {
		t.Fatalf("Unmarshal returned error: %v", err)
	}
	if params["code"] != "123456" {
		t.Fatalf("expected code=123456, got %+v", params)
	}
}

func TestClientSendReturnsTemplateNotFound(t *testing.T) {
	client, err := Builder{
		NewClient: func(cfg Config) (sendAPI, error) {
			return &fakeSendAPI{}, nil
		},
	}.Build(Config{
		AccessKeyID:     "ak",
		AccessKeySecret: "sk",
		RegionID:        "cn-hangzhou",
		DefaultSignName: "ACME",
		Templates:       map[string]Template{},
	})
	if err != nil {
		t.Fatalf("Build returned error: %v", err)
	}

	err = client.Send(t.Context(), "13800000000", "missing", map[string]string{"code": "123456"})
	if !errors.Is(err, smsprovider.ErrTemplateNotFound) {
		t.Fatalf("expected ErrTemplateNotFound, got %v", err)
	}
}

func TestClientSendWrapsProviderFailure(t *testing.T) {
	fake := &fakeSendAPI{
		response: &alisms.SendSmsResponse{
			Body: &alisms.SendSmsResponseBody{
				Code:    stringPtr("BUSINESS_LIMIT_CONTROL"),
				Message: stringPtr("limit exceeded"),
			},
		},
	}

	client, err := Builder{
		NewClient: func(cfg Config) (sendAPI, error) {
			return fake, nil
		},
	}.Build(Config{
		AccessKeyID:     "ak",
		AccessKeySecret: "sk",
		RegionID:        "cn-hangzhou",
		DefaultSignName: "ACME",
		Templates: map[string]Template{
			"login_code": {Code: "SMS_123456"},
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

func stringPtr(v string) *string {
	return &v
}
