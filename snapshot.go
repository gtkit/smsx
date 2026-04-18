package smsprovider

// ProviderConfigCloner allows provider-specific config payloads to define how
// the router snapshots them for later use.
type ProviderConfigCloner interface {
	CloneSMSProviderConfig() any
}

func cloneConfig(cfg Config) Config {
	if cfg.Providers == nil {
		return Config{
			Default: cfg.Default,
		}
	}

	providers := make(map[string]ProviderConfig, len(cfg.Providers))
	for route, providerCfg := range cfg.Providers {
		providers[route] = ProviderConfig{
			Driver: providerCfg.Driver,
			Config: cloneProviderRuntimeConfig(providerCfg.Config),
		}
	}

	return Config{
		Default:   cfg.Default,
		Providers: providers,
	}
}

func cloneProviderRuntimeConfig(raw any) any {
	if raw == nil {
		return nil
	}

	cloner, ok := raw.(ProviderConfigCloner)
	if !ok {
		return raw
	}
	return cloner.CloneSMSProviderConfig()
}
