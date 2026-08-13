package tencent

import (
	"context"
	"errors"
	"fmt"
	"slices"

	smsprovider "github.com/gtkit/smsx"
	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common"
	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common/profile"
	tcsms "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/sms/v20210111"
)

// Config configures the Tencent SMS provider.
type Config struct {
	SecretID        string              `json:"secret_id"`
	SecretKey       string              `json:"secret_key"`
	Region          string              `json:"region"`
	SDKAppID        string              `json:"sdk_app_id"`
	DefaultSignName string              `json:"default_sign_name"`
	ExtendCode      string              `json:"extend_code"`
	SessionContext  string              `json:"session_context"`
	SenderID        string              `json:"sender_id"`
	Templates       map[string]Template `json:"templates"`
}

// CloneSMSProviderConfig returns an isolated config snapshot for router caching.
func (c Config) CloneSMSProviderConfig() any {
	templates := make(map[string]Template, len(c.Templates))
	for key, template := range c.Templates {
		template.ParamOrder = slices.Clone(template.ParamOrder)
		templates[key] = template
	}

	return Config{
		SecretID:        c.SecretID,
		SecretKey:       c.SecretKey,
		Region:          c.Region,
		SDKAppID:        c.SDKAppID,
		DefaultSignName: c.DefaultSignName,
		ExtendCode:      c.ExtendCode,
		SessionContext:  c.SessionContext,
		SenderID:        c.SenderID,
		Templates:       templates,
	}
}

// Template maps a logical template key to Tencent SMS metadata.
type Template struct {
	ID         string   `json:"id"`
	SignName   string   `json:"sign_name"`
	ParamOrder []string `json:"param_order"`
}

// Builder builds Tencent-backed SMS clients.
type Builder struct {
	NewClient func(Config) (sendAPI, error)
}

type sendAPI interface {
	SendSmsWithContext(ctx context.Context, request *tcsms.SendSmsRequest) (*tcsms.SendSmsResponse, error)
}

type client struct {
	api sendAPI
	cfg Config
}

// Build creates a Tencent-backed smsprovider.SMSClient.
func (b Builder) Build(raw any) (smsprovider.SMSClient, error) {
	cfg, err := toConfig(raw)
	if err != nil {
		return nil, err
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
		return nil, fmt.Errorf("tencent: build client: %w", errors.Join(smsprovider.ErrInvalidConfig, err))
	}

	return &client{
		api: api,
		cfg: cfg,
	}, nil
}

func (c *client) Send(ctx context.Context, phone string, templateID string, params map[string]string) error {
	if ctx == nil || phone == "" || templateID == "" {
		return fmt.Errorf("tencent: send sms: %w", smsprovider.ErrInvalidArgument)
	}

	template, ok := c.cfg.Templates[templateID]
	if !ok {
		return fmt.Errorf("tencent: template %q: %w", templateID, smsprovider.ErrTemplateNotFound)
	}

	signName := template.SignName
	if signName == "" {
		signName = c.cfg.DefaultSignName
	}
	if signName == "" || template.ID == "" {
		return fmt.Errorf("tencent: template %q: %w", templateID, smsprovider.ErrInvalidConfig)
	}

	orderedParams, err := orderParams(template.ParamOrder, params)
	if err != nil {
		return err
	}

	request := tcsms.NewSendSmsRequest()
	request.PhoneNumberSet = []*string{stringPtr(phone)}
	request.SmsSdkAppId = stringPtr(c.cfg.SDKAppID)
	request.TemplateId = stringPtr(template.ID)
	request.SignName = stringPtr(signName)
	request.TemplateParamSet = orderedParams
	if c.cfg.ExtendCode != "" {
		request.ExtendCode = stringPtr(c.cfg.ExtendCode)
	}
	if c.cfg.SessionContext != "" {
		request.SessionContext = stringPtr(c.cfg.SessionContext)
	}
	if c.cfg.SenderID != "" {
		request.SenderId = stringPtr(c.cfg.SenderID)
	}

	response, err := c.api.SendSmsWithContext(ctx, request)
	if err != nil {
		return fmt.Errorf("tencent: send sms: %w", errors.Join(smsprovider.ErrSendFailed, err))
	}
	if response == nil || response.Response == nil || len(response.Response.SendStatusSet) == 0 {
		return fmt.Errorf("tencent: send sms: %w", errors.Join(smsprovider.ErrSendFailed, errors.New("empty response")))
	}

	for _, status := range response.Response.SendStatusSet {
		if stringValue(status.Code) != "Ok" {
			return fmt.Errorf("tencent: send sms: %w", errors.Join(smsprovider.ErrSendFailed, errors.New(stringValue(status.Message))))
		}
	}
	return nil
}

func newSDKClient(cfg Config) (sendAPI, error) {
	credential := common.NewCredential(cfg.SecretID, cfg.SecretKey)
	clientProfile := profile.NewClientProfile()
	return tcsms.NewClient(credential, cfg.Region, clientProfile)
}

func toConfig(raw any) (Config, error) {
	cfg, err := smsprovider.DecodeConfig[Config](raw)
	if err != nil {
		return Config{}, fmt.Errorf("tencent: config: %w", err)
	}
	return cfg, nil
}

func (c Config) validate() error {
	if c.SecretID == "" || c.SecretKey == "" || c.Region == "" || c.SDKAppID == "" {
		return fmt.Errorf("tencent: config: %w", smsprovider.ErrInvalidConfig)
	}
	return nil
}

func orderParams(order []string, params map[string]string) ([]*string, error) {
	if len(order) == 0 {
		return nil, nil
	}

	ordered := make([]*string, 0, len(order))
	for _, key := range order {
		value, ok := params[key]
		if !ok {
			return nil, fmt.Errorf("tencent: param %q: %w", key, smsprovider.ErrInvalidArgument)
		}
		ordered = append(ordered, stringPtr(value))
	}
	return ordered, nil
}

func stringPtr(v string) *string {
	return &v
}

func stringValue(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}
