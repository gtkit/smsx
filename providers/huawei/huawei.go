package huawei

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	jsonv2 "github.com/gtkit/json/v2"
	smsprovider "github.com/gtkit/smsx"
)

const (
	defaultEndpoint         = "https://smsapi.cn-north-4.myhuaweicloud.com:443/sms/batchSendSms/v1"
	wsseAuthorizationHeader = `WSSE realm="SDP",profile="UsernameToken",type="Appkey"`
)

// Config configures the Huawei Cloud domestic SMS provider.
type Config struct {
	AppKey    string              `json:"app_key"`
	AppSecret string              `json:"app_secret"`
	Endpoint  string              `json:"endpoint"`
	Timeout   time.Duration       `json:"timeout"`
	Templates map[string]Template `json:"templates"`
}

// CloneSMSProviderConfig returns an isolated config snapshot for router caching.
func (c Config) CloneSMSProviderConfig() any {
	templates := make(map[string]Template, len(c.Templates))
	for key, template := range c.Templates {
		template.ParamOrder = slices.Clone(template.ParamOrder)
		templates[key] = template
	}

	return Config{
		AppKey:    c.AppKey,
		AppSecret: c.AppSecret,
		Endpoint:  c.Endpoint,
		Timeout:   c.Timeout,
		Templates: templates,
	}
}

// Template maps a logical template key to Huawei-specific metadata.
type Template struct {
	ID             string   `json:"id"`
	Channel        string   `json:"channel"`
	Signature      string   `json:"signature"`
	ParamOrder     []string `json:"param_order"`
	StatusCallback string   `json:"status_callback"`
}

// Builder builds Huawei-backed SMS clients.
type Builder struct {
	NewClient func(Config) (requestDoer, error)
	Now       func() string
	Nonce     func() string
}

type requestDoer interface {
	Do(req *http.Request) (*http.Response, error)
}

type client struct {
	doer  requestDoer
	cfg   Config
	now   func() string
	nonce func() string
}

type sendResponse struct {
	Code        string           `json:"code"`
	Description string           `json:"description"`
	Result      []sendResultItem `json:"result"`
}

type sendResultItem struct {
	Status string `json:"status"`
}

// Build creates a Huawei-backed smsprovider.SMSClient.
func (b Builder) Build(raw any) (smsprovider.SMSClient, error) {
	cfg, err := toConfig(raw)
	if err != nil {
		return nil, err
	}
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	if cfg.Endpoint == "" {
		cfg.Endpoint = defaultEndpoint
	}

	newClient := b.NewClient
	if newClient == nil {
		newClient = newHTTPClient
	}

	doer, err := newClient(cfg)
	if err != nil {
		return nil, fmt.Errorf("huawei: build client: %w", errors.Join(smsprovider.ErrInvalidConfig, err))
	}

	now := b.Now
	if now == nil {
		now = func() string {
			return time.Now().UTC().Format("2006-01-02T15:04:05Z")
		}
	}

	nonce := b.Nonce
	if nonce == nil {
		nonce = defaultNonce
	}

	return &client{
		doer:  doer,
		cfg:   cfg,
		now:   now,
		nonce: nonce,
	}, nil
}

func (c *client) Send(ctx context.Context, phone string, templateID string, params map[string]string) error {
	if ctx == nil || phone == "" || templateID == "" {
		return fmt.Errorf("huawei: send sms: %w", smsprovider.ErrInvalidArgument)
	}

	template, ok := c.cfg.Templates[templateID]
	if !ok {
		return fmt.Errorf("huawei: template %q: %w", templateID, smsprovider.ErrTemplateNotFound)
	}
	if template.ID == "" || template.Channel == "" {
		return fmt.Errorf("huawei: template %q: %w", templateID, smsprovider.ErrInvalidConfig)
	}

	orderedParams, err := orderParams(template.ParamOrder, params)
	if err != nil {
		return err
	}
	paramPayload, err := jsonv2.Marshal(orderedParams)
	if err != nil {
		return fmt.Errorf("huawei: marshal template params: %w", errors.Join(smsprovider.ErrInvalidArgument, err))
	}

	form := url.Values{}
	form.Set("from", template.Channel)
	form.Set("to", phone)
	form.Set("templateId", template.ID)
	form.Set("templateParas", string(paramPayload))
	if template.Signature != "" {
		form.Set("signature", template.Signature)
	}
	if template.StatusCallback != "" {
		form.Set("statusCallback", template.StatusCallback)
	}

	created := c.now()
	nonce := c.nonce()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.Endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("huawei: create request: %w", errors.Join(smsprovider.ErrSendFailed, err))
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", wsseAuthorizationHeader)
	req.Header.Set("X-WSSE", buildWsseHeader(c.cfg.AppKey, c.cfg.AppSecret, created, nonce))

	resp, err := c.doer.Do(req)
	if err != nil {
		return fmt.Errorf("huawei: send sms: %w", errors.Join(smsprovider.ErrSendFailed, err))
	}
	if resp == nil || resp.Body == nil {
		return fmt.Errorf("huawei: send sms: %w", errors.Join(smsprovider.ErrSendFailed, errors.New("empty response")))
	}
	// 关闭错误显式丢弃：响应体已读完，此时的关闭失败既不影响拿到的数据，
	// 也没有可执行的补救动作；把它盖掉发送结果反而会误报一次成功的发送。
	defer func() { _ = resp.Body.Close() }()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("huawei: read response: %w", errors.Join(smsprovider.ErrSendFailed, err))
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("huawei: send sms: %w", errors.Join(smsprovider.ErrSendFailed, errors.New(string(data))))
	}

	var parsed sendResponse
	if err := jsonv2.Unmarshal(data, &parsed); err != nil {
		return fmt.Errorf("huawei: decode response: %w", errors.Join(smsprovider.ErrSendFailed, err))
	}
	if parsed.Code != "000000" {
		message := parsed.Description
		if message == "" {
			message = parsed.Code
		}
		return fmt.Errorf("huawei: send sms: %w", errors.Join(smsprovider.ErrSendFailed, errors.New(message)))
	}
	if len(parsed.Result) == 0 {
		return fmt.Errorf("huawei: send sms: %w", errors.Join(smsprovider.ErrSendFailed, errors.New("empty send results")))
	}
	for _, item := range parsed.Result {
		if item.Status != "000000" {
			message := item.Status
			if message == "" {
				message = "empty result status"
			}
			return fmt.Errorf("huawei: send sms: %w", errors.Join(smsprovider.ErrSendFailed, errors.New(message)))
		}
	}
	return nil
}

func newHTTPClient(cfg Config) (requestDoer, error) {
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return &http.Client{Timeout: timeout}, nil
}

func toConfig(raw any) (Config, error) {
	cfg, err := smsprovider.DecodeConfig[Config](raw)
	if err != nil {
		return Config{}, fmt.Errorf("huawei: config: %w", err)
	}
	return cfg, nil
}

func (c Config) validate() error {
	if c.AppKey == "" || c.AppSecret == "" {
		return fmt.Errorf("huawei: credentials: %w", smsprovider.ErrInvalidConfig)
	}
	return nil
}

func orderParams(order []string, params map[string]string) ([]string, error) {
	if len(order) == 0 {
		return nil, nil
	}
	ordered := make([]string, 0, len(order))
	for _, key := range order {
		value, ok := params[key]
		if !ok {
			return nil, fmt.Errorf("huawei: param %q: %w", key, smsprovider.ErrInvalidArgument)
		}
		ordered = append(ordered, value)
	}
	return ordered, nil
}

func buildWsseHeader(appKey string, appSecret string, created string, nonce string) string {
	sum := sha256.Sum256([]byte(nonce + created + appSecret))
	digest := base64.StdEncoding.EncodeToString(sum[:])
	return fmt.Sprintf(`UsernameToken Username="%s",PasswordDigest="%s",Nonce="%s",Created="%s"`, appKey, digest, nonce, created)
}

func defaultNonce() string {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf[:])
}
