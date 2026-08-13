package baidu

import (
	"context"
	"errors"
	"fmt"
	"maps"

	bcesms "github.com/baidubce/bce-sdk-go/services/sms"
	bceapi "github.com/baidubce/bce-sdk-go/services/sms/api"
	smsprovider "github.com/gtkit/smsx"
)

// Config configures the Baidu Cloud SMS provider.
type Config struct {
	AccessKeyID     string              `json:"access_key_id"`
	SecretAccessKey string              `json:"secret_access_key"`
	Endpoint        string              `json:"endpoint"`
	Templates       map[string]Template `json:"templates"`
}

// CloneSMSProviderConfig returns an isolated config snapshot for router caching.
func (c Config) CloneSMSProviderConfig() any {
	return Config{
		AccessKeyID:     c.AccessKeyID,
		SecretAccessKey: c.SecretAccessKey,
		Endpoint:        c.Endpoint,
		Templates:       maps.Clone(c.Templates),
	}
}

// Template maps a logical template key to Baidu-specific metadata.
type Template struct {
	ID          string `json:"id"`
	SignatureID string `json:"signature_id"`
}

// Builder builds Baidu-backed SMS clients.
type Builder struct {
	NewClient func(Config) (sendAPI, error)
}

type sendAPI interface {
	SendSms(args *bceapi.SendSmsArgs) (*bceapi.SendSmsResult, error)
}

type client struct {
	api sendAPI
	cfg Config
}

// Build creates a Baidu-backed smsprovider.SMSClient.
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
		return nil, fmt.Errorf("baidu: build client: %w", errors.Join(smsprovider.ErrInvalidConfig, err))
	}

	return &client{
		api: api,
		cfg: cfg,
	}, nil
}

func (c *client) Send(ctx context.Context, phone string, templateID string, params map[string]string) error {
	if ctx == nil || phone == "" || templateID == "" {
		return fmt.Errorf("baidu: send sms: %w", smsprovider.ErrInvalidArgument)
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("baidu: send sms: %w", errors.Join(smsprovider.ErrSendFailed, err))
	}

	template, ok := c.cfg.Templates[templateID]
	if !ok {
		return fmt.Errorf("baidu: template %q: %w", templateID, smsprovider.ErrTemplateNotFound)
	}
	if template.ID == "" || template.SignatureID == "" {
		return fmt.Errorf("baidu: template %q: %w", templateID, smsprovider.ErrInvalidConfig)
	}

	contentVar := make(map[string]interface{}, len(params))
	for key, value := range params {
		contentVar[key] = value
	}

	resp, err := c.api.SendSms(&bceapi.SendSmsArgs{
		Mobile:      phone,
		Template:    template.ID,
		SignatureId: template.SignatureID,
		ContentVar:  contentVar,
	})
	if err != nil {
		return fmt.Errorf("baidu: send sms: %w", errors.Join(smsprovider.ErrSendFailed, err))
	}
	if resp == nil {
		return fmt.Errorf("baidu: send sms: %w", errors.Join(smsprovider.ErrSendFailed, errors.New("empty response")))
	}
	if resp.Code != "1000" {
		message := resp.Message
		if message == "" {
			message = resp.Code
		}
		return fmt.Errorf("baidu: send sms: %w", errors.Join(smsprovider.ErrSendFailed, errors.New(message)))
	}
	if len(resp.Data) == 0 {
		return fmt.Errorf("baidu: send sms: %w", errors.Join(smsprovider.ErrSendFailed, errors.New("empty send items")))
	}
	for _, item := range resp.Data {
		if item.Code != "1000" {
			message := item.Message
			if message == "" {
				message = item.Code
			}
			return fmt.Errorf("baidu: send sms: %w", errors.Join(smsprovider.ErrSendFailed, errors.New(message)))
		}
	}
	return nil
}

func newSDKClient(cfg Config) (sendAPI, error) {
	return bcesms.NewClient(cfg.AccessKeyID, cfg.SecretAccessKey, cfg.Endpoint)
}

func toConfig(raw any) (Config, error) {
	cfg, err := smsprovider.DecodeConfig[Config](raw)
	if err != nil {
		return Config{}, fmt.Errorf("baidu: config: %w", err)
	}
	return cfg, nil
}

func (c Config) validate() error {
	if c.AccessKeyID == "" || c.SecretAccessKey == "" {
		return fmt.Errorf("baidu: credentials: %w", smsprovider.ErrInvalidConfig)
	}
	return nil
}
