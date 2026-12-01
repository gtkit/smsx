package baidu

import (
	"context"
	"errors"
	"time"

	"github.com/baidubce/bce-sdk-go/bce"
	bcesms "github.com/baidubce/bce-sdk-go/services/sms"
	bceapi "github.com/baidubce/bce-sdk-go/services/sms/api"
)

type sdkSMSClient struct {
	*bcesms.Client
}

func newSDKClient(cfg Config) (sendAPI, error) {
	client, err := bcesms.NewClient(cfg.AccessKeyID, cfg.SecretAccessKey, cfg.Endpoint)
	if err != nil {
		return nil, err
	}
	return sdkSMSClient{Client: client}, nil
}

func (c sdkSMSClient) sendWithContext(ctx context.Context, args *bceapi.SendSmsArgs) (*bceapi.SendSmsResult, error) {
	// With a request context set, the SDK skips applying its connection timeout.
	timeout := time.Duration(c.Config.ConnectionTimeoutInMillis) * time.Millisecond
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	config := *c.Config
	config.Retry = requestRetryPolicy{RetryPolicy: config.Retry, ctx: ctx}
	client := *c.BceClient
	client.Config = &config
	resp, err := bceapi.SendSms(requestClient{BceClient: &client, ctx: ctx}, args)
	if err != nil && ctx.Err() != nil {
		return nil, errors.Join(err, ctx.Err())
	}
	return resp, err
}

type requestClient struct {
	*bce.BceClient
	ctx context.Context
}

func (c requestClient) SendRequest(req *bce.BceRequest, resp *bce.BceResponse) error {
	req.SetContext(c.ctx)
	return c.BceClient.SendRequest(req, resp)
}

type requestRetryPolicy struct {
	bce.RetryPolicy
	ctx context.Context
}

func (p requestRetryPolicy) ShouldRetry(err bce.BceError, attempts int) bool {
	return p.ctx.Err() == nil && p.RetryPolicy.ShouldRetry(err, attempts)
}

func (p requestRetryPolicy) GetDelayBeforeNextRetryInMillis(err bce.BceError, attempts int) time.Duration {
	// The SDK sleeps for the returned duration. Wait here so cancellation can interrupt it.
	timer := time.NewTimer(p.RetryPolicy.GetDelayBeforeNextRetryInMillis(err, attempts))
	defer timer.Stop()
	select {
	case <-p.ctx.Done():
	case <-timer.C:
	}
	return 0
}
