package baidu

import (
	"context"
	"errors"
	"testing"

	bceapi "github.com/baidubce/bce-sdk-go/services/sms/api"
	smsprovider "github.com/gtkit/smsx"
)

type fakeSMSClient struct {
	args *bceapi.SendSmsArgs
	resp *bceapi.SendSmsResult
	err  error
}

func (f *fakeSMSClient) SendSms(args *bceapi.SendSmsArgs) (*bceapi.SendSmsResult, error) {
	f.args = args
	return f.resp, f.err
}

func TestBuilderBuildRejectsWrongConfigType(t *testing.T) {
	_, err := Builder{}.Build(struct{}{})
	if !errors.Is(err, smsprovider.ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig, got %v", err)
	}
}

func TestClientSendBuildsBaiduRequest(t *testing.T) {
	fake := &fakeSMSClient{
		resp: &bceapi.SendSmsResult{
			Code:    "1000",
			Message: "success",
			Data: []bceapi.SendMessageItem{
				{Code: "1000", Mobile: "13800000000"},
			},
		},
	}

	client, err := Builder{
		NewClient: func(cfg Config) (sendAPI, error) {
			return fake, nil
		},
	}.Build(Config{
		AccessKeyID:     "ak",
		SecretAccessKey: "sk",
		Templates: map[string]Template{
			"login_code": {
				ID:          "sms-tpl-1",
				SignatureID: "sign-1",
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

	if fake.args == nil {
		t.Fatal("expected args to be captured")
	}
	if fake.args.Mobile != "13800000000" {
		t.Fatalf("unexpected mobile: %s", fake.args.Mobile)
	}
	if fake.args.Template != "sms-tpl-1" {
		t.Fatalf("unexpected template: %s", fake.args.Template)
	}
	if fake.args.SignatureId != "sign-1" {
		t.Fatalf("unexpected signature id: %s", fake.args.SignatureId)
	}
	if got := fake.args.ContentVar["code"]; got != "123456" {
		t.Fatalf("unexpected content var: %#v", fake.args.ContentVar)
	}
}

func TestClientSendReturnsTemplateNotFound(t *testing.T) {
	client, err := Builder{
		NewClient: func(cfg Config) (sendAPI, error) {
			return &fakeSMSClient{}, nil
		},
	}.Build(Config{
		AccessKeyID:     "ak",
		SecretAccessKey: "sk",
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
	fake := &fakeSMSClient{
		resp: &bceapi.SendSmsResult{
			Code:    "2000",
			Message: "failed",
			Data:    []bceapi.SendMessageItem{},
		},
	}

	client, err := Builder{
		NewClient: func(cfg Config) (sendAPI, error) {
			return fake, nil
		},
	}.Build(Config{
		AccessKeyID:     "ak",
		SecretAccessKey: "sk",
		Templates: map[string]Template{
			"login_code": {
				ID:          "sms-tpl-1",
				SignatureID: "sign-1",
			},
		},
	})
	if err != nil {
		t.Fatalf("Build returned error: %v", err)
	}

	err = client.Send(context.Background(), "13800000000", "login_code", map[string]string{"code": "123456"})
	if !errors.Is(err, smsprovider.ErrSendFailed) {
		t.Fatalf("expected ErrSendFailed, got %v", err)
	}
}
