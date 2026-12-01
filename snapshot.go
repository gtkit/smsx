package smsprovider

import "reflect"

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
	switch cfg := raw.(type) {
	case ProviderConfigCloner:
		return cfg.CloneSMSProviderConfig()
	case map[string]any:
		return clonePayload(reflect.ValueOf(cfg), make(map[payloadVisit]reflect.Value)).Interface()
	default:
		return raw
	}
}

type payloadVisit struct {
	typ     reflect.Type
	address uintptr
	length  int
}

// clonePayload copies the containers used by map configs, including shared or cyclic subtrees.
func clonePayload(value reflect.Value, seen map[payloadVisit]reflect.Value) reflect.Value {
	typ := value.Type()
	switch value.Kind() {
	case reflect.Interface:
		if !value.IsNil() {
			out := reflect.New(typ).Elem()
			out.Set(clonePayload(value.Elem(), seen))
			return out
		}
	case reflect.Map, reflect.Slice:
		if value.IsNil() {
			return value
		}
		key := payloadVisit{typ: typ, address: value.Pointer(), length: value.Len()}
		if out, ok := seen[key]; ok {
			return out
		}
		if value.Kind() == reflect.Map {
			out := reflect.MakeMapWithSize(typ, value.Len())
			seen[key] = out
			for k, v := range value.Seq2() {
				out.SetMapIndex(k, clonePayload(v, seen))
			}
			return out
		}
		out := reflect.MakeSlice(typ, value.Len(), value.Len())
		seen[key] = out
		for i := range value.Len() {
			out.Index(i).Set(clonePayload(value.Index(i), seen))
		}
		return out
	case reflect.Array:
		out := reflect.New(typ).Elem()
		for i := range value.Len() {
			out.Index(i).Set(clonePayload(value.Index(i), seen))
		}
		return out
	}
	return value
}
