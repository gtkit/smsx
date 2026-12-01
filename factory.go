package smsprovider

import (
	"fmt"
	"reflect"
	"strings"
	"sync"
)

var (
	registryMu       sync.RWMutex
	providerRegistry = make(map[string]ProviderBuilder)
)

// RegisterProvider registers a provider builder under a driver name.
func RegisterProvider(driver string, builder ProviderBuilder) error {
	driver = strings.TrimSpace(driver)
	if driver == "" {
		return fmt.Errorf("smsprovider: register provider: %w", ErrInvalidArgument)
	}
	if isNilProviderBuilder(builder) {
		return fmt.Errorf("smsprovider: register provider %q: %w", driver, ErrInvalidArgument)
	}

	registryMu.Lock()
	defer registryMu.Unlock()

	if _, exists := providerRegistry[driver]; exists {
		return fmt.Errorf("smsprovider: register provider %q: %w", driver, ErrProviderAlreadyRegistered)
	}

	providerRegistry[driver] = builder
	return nil
}

// GetProvider returns the registered builder for a driver.
func GetProvider(driver string) (ProviderBuilder, error) {
	driver = strings.TrimSpace(driver)
	if driver == "" {
		return nil, fmt.Errorf("smsprovider: get provider: %w", ErrInvalidArgument)
	}

	registryMu.RLock()
	defer registryMu.RUnlock()

	builder, ok := providerRegistry[driver]
	if !ok {
		return nil, fmt.Errorf("smsprovider: get provider %q: %w", driver, ErrProviderNotFound)
	}
	return builder, nil
}

func isNilProviderBuilder(builder ProviderBuilder) bool {
	if builder == nil {
		return true
	}

	value := reflect.ValueOf(builder)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return value.IsNil()
	default:
		return false
	}
}
