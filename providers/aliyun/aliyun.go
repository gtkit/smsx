package aliyun

import (
	"context"
	"errors"
	"fmt"
	"maps"

	openapiutil "github.com/alibabacloud-go/darabonba-openapi/v2/utils"
	alisms "github.com/alibabacloud-go/dysmsapi-20170525/v5/client"
	"github.com/alibabacloud-go/tea/dara"
	jsonv2 "github.com/gtkit/json/v2"
	smsprovider "github.com/gtkit/smsx"
)

// Config configures the Aliyun SMS provider.
type Config struct {
	AccessKeyID     string              `json:"access_key_id"`
	AccessKeySecret string              `json:"access_key_secret"`
	RegionID        string              `json:"region_id"`
	Endpoint        string              `json:"endpoint"`
	DefaultSignName string              `json:"default_sign_name"`
	Templates       map[string]Template `json:"templates"`
}

// CloneSMSProviderConfig returns an isolated config snapshot for router caching.
func (c Config) CloneSMSProviderConfig() any {
	return Config{
		AccessKeyID:     c.AccessKeyID,
		AccessKeySecret: c.AccessKeySecret,
		RegionID:        c.RegionID,
		Endpoint:        c.Endpoint,
		DefaultSignName: c.DefaultSignName,
		Templates:       maps.Clone(c.Templates),
	}
}

// Template maps a logical template key to Aliyun metadata.
type Template struct {
	Code     string `json:"code"`
	SignName string `json:"sign_name"`
}

// Builder builds Aliyun-backed SMS clients.
type Builder struct {
	NewClient func(Config) (sendAPI, error)
}

type sendAPI interface {
	SendSmsWithContext(ctx context.Context, request *alisms.SendSmsRequest, runtime *dara.RuntimeOptions) (*alisms.SendSmsResponse, error)
}

type client struct {
	api sendAPI
	cfg Config
}

// Build creates an Aliyun-backed smsprovider.SMSClient.
func (b Builder) Build(raw any) (smsprovider.SMSClient, error) {
	cfg, err := toConfig(raw)
	if err != nil {
		return nil, err
	}
	if cfg.RegionID == "" {
		cfg.RegionID = "cn-hangzhou"
	}
	if err := cfg.validate(); err != nil {
		return nil, err
	}

	newClient := b.NewClient
	if newClient == nil {
		newClient = newSDKClient
	}

	api, err := newClient(cfg)
	if err != nil {
		return nil, fmt.Errorf("aliyun: build client: %w", errors.Join(smsprovider.ErrInvalidConfig, err))
	}

	return &client{
		api: api,
		cfg: cfg,
	}, nil
}

func (c *client) Send(ctx context.Context, phone string, templateID string, params map[string]string) error {
	if ctx == nil || phone == "" || templateID == "" {
		return fmt.Errorf("aliyun: send sms: %w", smsprovider.ErrInvalidArgument)
	}

	template, ok := c.cfg.Templates[templateID]
	if !ok {
		return fmt.Errorf("aliyun: template %q: %w", templateID, smsprovider.ErrTemplateNotFound)
	}

	signName := template.SignName
	if signName == "" {
		signName = c.cfg.DefaultSignName
	}
	if signName == "" || template.Code == "" {
		return fmt.Errorf("aliyun: template %q: %w", templateID, smsprovider.ErrInvalidConfig)
	}

	if params == nil {
		params = map[string]string{}
	}

	payload, err := jsonv2.Marshal(params)
	if err != nil {
		return fmt.Errorf("aliyun: marshal params: %w", errors.Join(smsprovider.ErrInvalidArgument, err))
	}

	request := new(alisms.SendSmsRequest)
	request.SetPhoneNumbers(phone).
		SetSignName(signName).
		SetTemplateCode(template.Code).
		SetTemplateParam(string(payload))

	response, err := c.api.SendSmsWithContext(ctx, request, &dara.RuntimeOptions{})
	if err != nil {
		return fmt.Errorf("aliyun: send sms: %w", errors.Join(smsprovider.ErrSendFailed, err))
	}
	if response == nil || response.Body == nil {
		return fmt.Errorf("aliyun: send sms: %w", errors.Join(smsprovider.ErrSendFailed, errors.New("empty response")))
	}
	if stringValue(response.Body.Code) != "OK" {
		return fmt.Errorf("aliyun: send sms: %w", errors.Join(smsprovider.ErrSendFailed, errors.New(stringValue(response.Body.Message))))
	}
	return nil
}

func newSDKClient(cfg Config) (sendAPI, error) {
	sdkCfg := &openapiutil.Config{
		AccessKeyId:     &cfg.AccessKeyID,
		AccessKeySecret: &cfg.AccessKeySecret,
		RegionId:        &cfg.RegionID,
	}
	if cfg.Endpoint != "" {
		sdkCfg.Endpoint = &cfg.Endpoint
	}
	return alisms.NewClient(sdkCfg)
}

func toConfig(raw any) (Config, error) {
	cfg, err := smsprovider.DecodeConfig[Config](raw)
	if err != nil {
		return Config{}, fmt.Errorf("aliyun: config: %w", err)
	}
	return cfg, nil
}

func (c Config) validate() error {
	if c.AccessKeyID == "" || c.AccessKeySecret == "" {
		return fmt.Errorf("aliyun: credentials: %w", smsprovider.ErrInvalidConfig)
	}
	return nil
}

func stringValue(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}
