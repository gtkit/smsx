package tencent

import (
	"context"
	"errors"
	"testing"

	smsprovider "github.com/gtkit/smsx"
	tcsms "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/sms/v20210111"
)

type fakeSendAPI struct {
	request  *tcsms.SendSmsRequest
	response *tcsms.SendSmsResponse
	err      error
}

func (f *fakeSendAPI) SendSmsWithContext(ctx context.Context, request *tcsms.SendSmsRequest) (*tcsms.SendSmsResponse, error) {
	f.request = request
	return f.response, f.err
}

func TestBuilderBuildRejectsWrongConfigType(t *testing.T) {
	_, err := Builder{}.Build(struct{}{})
	if !errors.Is(err, smsprovider.ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig, got %v", err)
	}
}

func TestClientSendOrdersTemplateParams(t *testing.T) {
	fake := &fakeSendAPI{
		response: &tcsms.SendSmsResponse{
			Response: &tcsms.SendSmsResponseParams{
				SendStatusSet: []*tcsms.SendStatus{
					{
						Code:    stringPtr("Ok"),
						Message: stringPtr("send success"),
					},
				},
			},
		},
	}

	client, err := Builder{
		NewClient: func(cfg Config) (sendAPI, error) {
			return fake, nil
		},
	}.Build(Config{
		SecretID:        "sid",
		SecretKey:       "skey",
		Region:          "ap-guangzhou",
		SDKAppID:        "1400000000",
		DefaultSignName: "ACME",
		Templates: map[string]Template{
			"login_code": {
				ID:         "123456",
				ParamOrder: []string{"code", "minutes"},
			},
		},
	})
	if err != nil {
		t.Fatalf("Build returned error: %v", err)
	}

	err = client.Send(t.Context(), "+8613800000000", "login_code", map[string]string{
		"minutes": "5",
		"code":    "123456",
	})
	if err != nil {
		t.Fatalf("Send returned error: %v", err)
	}

	if fake.request == nil {
		t.Fatal("expected request to be captured")
	}
	if fake.request.TemplateId == nil || *fake.request.TemplateId != "123456" {
		t.Fatalf("unexpected template id: %+v", fake.request.TemplateId)
	}
	if fake.request.SignName == nil || *fake.request.SignName != "ACME" {
		t.Fatalf("unexpected sign name: %+v", fake.request.SignName)
	}
	if len(fake.request.TemplateParamSet) != 2 {
		t.Fatalf("expected 2 template params, got %d", len(fake.request.TemplateParamSet))
	}
	if *fake.request.TemplateParamSet[0] != "123456" || *fake.request.TemplateParamSet[1] != "5" {
		t.Fatalf("unexpected param order: %+v", fake.request.TemplateParamSet)
	}
}

func TestClientSendFailsOnMissingTemplateParam(t *testing.T) {
	client, err := Builder{
		NewClient: func(cfg Config) (sendAPI, error) {
			return &fakeSendAPI{}, nil
		},
	}.Build(Config{
		SecretID:        "sid",
		SecretKey:       "skey",
		Region:          "ap-guangzhou",
		SDKAppID:        "1400000000",
		DefaultSignName: "ACME",
		Templates: map[string]Template{
			"login_code": {
				ID:         "123456",
				ParamOrder: []string{"code", "minutes"},
			},
		},
	})
	if err != nil {
		t.Fatalf("Build returned error: %v", err)
	}

	err = client.Send(t.Context(), "+8613800000000", "login_code", map[string]string{"code": "123456"})
	if !errors.Is(err, smsprovider.ErrInvalidArgument) {
		t.Fatalf("expected ErrInvalidArgument, got %v", err)
	}
}

func TestClientSendWrapsProviderFailure(t *testing.T) {
	fake := &fakeSendAPI{
		response: &tcsms.SendSmsResponse{
			Response: &tcsms.SendSmsResponseParams{
				SendStatusSet: []*tcsms.SendStatus{
					{
						Code:    stringPtr("FailedOperation.OtherError"),
						Message: stringPtr("quota exceeded"),
					},
				},
			},
		},
	}

	client, err := Builder{
		NewClient: func(cfg Config) (sendAPI, error) {
			return fake, nil
		},
	}.Build(Config{
		SecretID:        "sid",
		SecretKey:       "skey",
		Region:          "ap-guangzhou",
		SDKAppID:        "1400000000",
		DefaultSignName: "ACME",
		Templates: map[string]Template{
			"login_code": {
				ID:         "123456",
				ParamOrder: []string{"code"},
			},
		},
	})
	if err != nil {
		t.Fatalf("Build returned error: %v", err)
	}

	err = client.Send(t.Context(), "+8613800000000", "login_code", map[string]string{"code": "123456"})
	if !errors.Is(err, smsprovider.ErrSendFailed) {
		t.Fatalf("expected ErrSendFailed, got %v", err)
	}
}
