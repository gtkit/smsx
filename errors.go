package smsprovider

import "errors"

var (
	// ErrProviderNotFound indicates that no registered provider builder exists for the requested driver.
	ErrProviderNotFound = errors.New("smsprovider: provider not found")
	// ErrProviderAlreadyRegistered indicates that a provider driver name has been registered more than once.
	ErrProviderAlreadyRegistered = errors.New("smsprovider: provider already registered")
	// ErrRouteNotFound indicates that no logical route config or injected client exists for the requested route.
	ErrRouteNotFound = errors.New("smsprovider: route not found")
	// ErrInvalidConfig indicates that provider or router configuration is malformed.
	ErrInvalidConfig = errors.New("smsprovider: invalid config")
	// ErrTemplateNotFound indicates that the requested logical template key does not exist for a provider.
	ErrTemplateNotFound = errors.New("smsprovider: template not found")
	// ErrInvalidArgument indicates that a public API received an invalid argument.
	ErrInvalidArgument = errors.New("smsprovider: invalid argument")
	// ErrSendFailed indicates that a provider attempted to send an SMS but the downstream operation failed.
	ErrSendFailed = errors.New("smsprovider: send failed")
)
