package smsprovider

import "context"

// SMSClient sends a single SMS message through a vendor-specific implementation.
type SMSClient interface {
	Send(ctx context.Context, phone string, templateID string, params map[string]string) error
}

// ProviderBuilder builds an SMSClient from provider-specific configuration.
type ProviderBuilder interface {
	Build(cfg any) (SMSClient, error)
}
