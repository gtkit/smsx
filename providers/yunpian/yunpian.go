package yunpian

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/gtkit/httpc"
	jsonv2 "github.com/gtkit/json/v2"
	smsprovider "github.com/gtkit/smsx"
)

const defaultBaseURL = "https://sms.yunpian.com/v2/sms/tpl_single_send.json"

// Config configures the Yunpian domestic template SMS provider.
type Config struct {
	APIKey    string              `json:"api_key"`
	BaseURL   string              `json:"base_url"`
	Templates map[string]Template `json:"templates"`
}

// CloneSMSProviderConfig returns an isolated config snapshot for router caching.
func (c Config) CloneSMSProviderConfig() any {
	templates := make(map[string]Template, len(c.Templates))
	for key, template := range c.Templates {
		template.VarMapping = maps.Clone(template.VarMapping)
		templates[key] = template
	}

	return Config{
		APIKey:    c.APIKey,
		BaseURL:   c.BaseURL,
		Templates: templates,
	}
}

// Template maps a logical template key to Yunpian metadata.
type Template struct {
	ID         int64             `json:"id"`
	VarMapping map[string]string `json:"var_mapping"`
}

// Builder builds Yunpian-backed SMS clients.
type Builder struct {
	NewClient func(Config) (requestDoer, error)
}

type requestDoer interface {
	Do(req *http.Request) (*http.Response, error)
}

type client struct {
	doer requestDoer
	cfg  Config
}

type sendResponse struct {
	Code   int    `json:"code"`
	Msg    string `json:"msg"`
	Detail string `json:"detail"`
}

// Build creates a Yunpian-backed smsprovider.SMSClient.
func (b Builder) Build(raw any) (smsprovider.SMSClient, error) {
	cfg, err := toConfig(raw)
	if err != nil {
		return nil, err
	}
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = defaultBaseURL
	}

	newClient := b.NewClient
	if newClient == nil {
		newClient = newHTTPClient
	}

	doer, err := newClient(cfg)
	if err != nil {
		return nil, fmt.Errorf("yunpian: build client: %w", errors.Join(smsprovider.ErrInvalidConfig, err))
	}

	return &client{
		doer: doer,
		cfg:  cfg,
	}, nil
}

func (c *client) Send(ctx context.Context, phone string, templateID string, params map[string]string) error {
	if ctx == nil || phone == "" || templateID == "" {
		return fmt.Errorf("yunpian: send sms: %w", smsprovider.ErrInvalidArgument)
	}

	template, ok := c.cfg.Templates[templateID]
	if !ok {
		return fmt.Errorf("yunpian: template %q: %w", templateID, smsprovider.ErrTemplateNotFound)
	}
	if template.ID == 0 {
		return fmt.Errorf("yunpian: template %q: %w", templateID, smsprovider.ErrInvalidConfig)
	}

	tplValue, err := buildTemplateValue(template.VarMapping, params)
	if err != nil {
		return err
	}

	form := url.Values{}
	form.Set("apikey", c.cfg.APIKey)
	form.Set("mobile", phone)
	form.Set("tpl_id", fmt.Sprintf("%d", template.ID))
	form.Set("tpl_value", tplValue)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.BaseURL, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("yunpian: create request: %w", errors.Join(smsprovider.ErrSendFailed, err))
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
	req.Header.Set("Accept", "application/json;charset=utf-8")

	resp, err := c.doer.Do(req)
	if err != nil {
		return fmt.Errorf("yunpian: send sms: %w", errors.Join(smsprovider.ErrSendFailed, err))
	}
	if resp == nil || resp.Body == nil {
		return fmt.Errorf("yunpian: send sms: %w", errors.Join(smsprovider.ErrSendFailed, errors.New("empty response")))
	}
	// 关闭错误显式丢弃：响应体已读完，此时的关闭失败既不影响拿到的数据，
	// 也没有可执行的补救动作；把它盖掉发送结果反而会误报一次成功的发送。
	defer func() { _ = resp.Body.Close() }()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("yunpian: read response: %w", errors.Join(smsprovider.ErrSendFailed, err))
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("yunpian: send sms: %w", errors.Join(smsprovider.ErrSendFailed, errors.New(string(data))))
	}

	var parsed sendResponse
	if err := jsonv2.Unmarshal(data, &parsed); err != nil {
		return fmt.Errorf("yunpian: decode response: %w", errors.Join(smsprovider.ErrSendFailed, err))
	}
	if parsed.Code != 0 {
		message := parsed.Detail
		if message == "" {
			message = parsed.Msg
		}
		if message == "" {
			message = fmt.Sprintf("code=%d", parsed.Code)
		}
		return fmt.Errorf("yunpian: send sms: %w", errors.Join(smsprovider.ErrSendFailed, errors.New(message)))
	}
	return nil
}

func newHTTPClient(cfg Config) (requestDoer, error) {
	return httpc.New(), nil
}

func toConfig(raw any) (Config, error) {
	cfg, err := smsprovider.DecodeConfig[Config](raw)
	if err != nil {
		return Config{}, fmt.Errorf("yunpian: config: %w", err)
	}
	return cfg, nil
}

func (c Config) validate() error {
	if c.APIKey == "" {
		return fmt.Errorf("yunpian: credentials: %w", smsprovider.ErrInvalidConfig)
	}
	return nil
}

func buildTemplateValue(mapping map[string]string, params map[string]string) (string, error) {
	if len(mapping) == 0 {
		return "", nil
	}

	placeholders := make([]string, 0, len(mapping))
	for placeholder := range mapping {
		placeholders = append(placeholders, placeholder)
	}
	slices.Sort(placeholders)

	parts := make([]string, 0, len(placeholders))
	for _, placeholder := range placeholders {
		paramKey := mapping[placeholder]
		value, ok := params[paramKey]
		if !ok {
			return "", fmt.Errorf("yunpian: param %q: %w", paramKey, smsprovider.ErrInvalidArgument)
		}
		parts = append(parts, url.QueryEscape(placeholder)+"="+url.QueryEscape(value))
	}
	return strings.Join(parts, "&"), nil
}
