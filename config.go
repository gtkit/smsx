package smsprovider

// ProviderConfig binds a logical route to a concrete provider driver and config payload.
type ProviderConfig struct {
	Driver string
	Config any
}

// Config controls route resolution for a Router.
type Config struct {
	Default   string
	Providers map[string]ProviderConfig
}
