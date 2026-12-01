package smsprovider

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"sync"
)

// Router resolves logical route names into SMS clients.
// Router is safe for concurrent use by multiple goroutines.
type Router struct {
	mu      sync.RWMutex
	cfg     Config
	clients map[string]SMSClient
	builds  map[string]*routeBuild
}

type routeBuild struct {
	done   chan struct{}
	client SMSClient
	err    error
	stale  bool
	cfg    ProviderConfig
}

// NewRouter creates a Router from the provided configuration.
func NewRouter(cfg Config) (*Router, error) {
	if err := validateConfig(cfg); err != nil {
		return nil, err
	}

	return &Router{
		cfg:     cloneConfig(cfg),
		clients: make(map[string]SMSClient),
		builds:  make(map[string]*routeBuild),
	}, nil
}

// Register injects a prebuilt client for a logical route.
func (r *Router) Register(name string, client SMSClient) error {
	name = strings.TrimSpace(name)
	if name == "" || client == nil {
		return fmt.Errorf("smsprovider: register client: %w", ErrInvalidArgument)
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	r.clients[name] = client
	return nil
}

// GetClient resolves or builds a client for a logical route.
func (r *Router) GetClient(ctx context.Context, name string) (SMSClient, error) {
	if ctx == nil {
		return nil, fmt.Errorf("smsprovider: get client: %w", ErrInvalidArgument)
	}

	route, err := r.resolveRouteName(name)
	if err != nil {
		return nil, err
	}

	for {
		r.mu.Lock()
		if client, ok := r.clients[route]; ok {
			r.mu.Unlock()
			return client, nil
		}
		if build, ok := r.builds[route]; ok {
			r.mu.Unlock()

			select {
			case <-build.done:
				if build.stale {
					continue
				}
				return build.client, build.err
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}

		providerCfg, ok := r.cfg.Providers[route]
		if !ok {
			r.mu.Unlock()
			return nil, fmt.Errorf("smsprovider: route %q: %w", route, ErrRouteNotFound)
		}

		build := &routeBuild{
			done: make(chan struct{}),
			cfg:  providerCfg,
		}
		r.builds[route] = build
		r.mu.Unlock()

		builder, err := GetProvider(providerCfg.Driver)
		if err == nil {
			build.client, err = builder.Build(providerCfg.Config)
		}
		build.err = err

		r.mu.Lock()
		currentCfg, ok := r.cfg.Providers[route]
		build.stale = !ok || !reflect.DeepEqual(currentCfg, build.cfg)
		if !build.stale && build.err == nil {
			if existing, ok := r.clients[route]; ok {
				build.client = existing
			} else {
				r.clients[route] = build.client
			}
		}
		delete(r.builds, route)
		close(build.done)
		r.mu.Unlock()

		if build.stale {
			continue
		}
		return build.client, build.err
	}
}

// Send resolves a route client and sends an SMS through it.
func (r *Router) Send(ctx context.Context, name string, phone string, templateID string, params map[string]string) error {
	client, err := r.GetClient(ctx, name)
	if err != nil {
		return err
	}
	return client.Send(ctx, phone, templateID, params)
}

// UpdateConfig replaces the router configuration and preserves cached clients whose
// route configuration is unchanged.
func (r *Router) UpdateConfig(cfg Config) error {
	if err := validateConfig(cfg); err != nil {
		return err
	}
	nextCfg := cloneConfig(cfg)

	r.mu.Lock()
	defer r.mu.Unlock()

	nextClients := make(map[string]SMSClient, len(r.clients))
	for route, client := range r.clients {
		oldCfg, oldExists := r.cfg.Providers[route]
		newCfg, newExists := nextCfg.Providers[route]

		switch {
		case !oldExists && !newExists:
			nextClients[route] = client
		case oldExists && newExists && reflect.DeepEqual(oldCfg, newCfg):
			nextClients[route] = client
		}
	}

	r.cfg = nextCfg
	r.clients = nextClients
	return nil
}

func (r *Router) resolveRouteName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name != "" {
		return name, nil
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	if r.cfg.Default == "" {
		return "", fmt.Errorf("smsprovider: resolve route: %w", ErrRouteNotFound)
	}
	return r.cfg.Default, nil
}

func validateConfig(cfg Config) error {
	defaultRoute := strings.TrimSpace(cfg.Default)
	if defaultRoute != "" {
		if _, ok := cfg.Providers[defaultRoute]; !ok {
			return fmt.Errorf("smsprovider: default route %q: %w", cfg.Default, ErrInvalidConfig)
		}
	}

	for route, providerCfg := range cfg.Providers {
		if strings.TrimSpace(route) == "" {
			return fmt.Errorf("smsprovider: route name: %w", ErrInvalidConfig)
		}
		if strings.TrimSpace(providerCfg.Driver) == "" {
			return fmt.Errorf("smsprovider: route %q driver: %w", route, ErrInvalidConfig)
		}
		if value := reflect.ValueOf(providerCfg.Config); value.Kind() == reflect.Pointer && value.IsNil() {
			return fmt.Errorf("smsprovider: route %q nil config pointer: %w", route, ErrInvalidConfig)
		}
	}
	return nil
}
