package smsprovider

import (
	"context"
	"errors"
	"testing"
)

type stubBuilder struct{}

func (stubBuilder) Build(cfg any) (SMSClient, error) {
	return stubClient{}, nil
}

type stubClient struct{}

func (stubClient) Send(ctx context.Context, phone string, templateID string, params map[string]string) error {
	return nil
}

type nilBuilder struct{}

func (*nilBuilder) Build(cfg any) (SMSClient, error) {
	return stubClient{}, nil
}

func resetRegistryForTest() {
	registryMu.Lock()
	defer registryMu.Unlock()
	providerRegistry = make(map[string]ProviderBuilder)
}

func TestRegisterProviderStoresBuilder(t *testing.T) {
	resetRegistryForTest()
	t.Cleanup(resetRegistryForTest)

	builder := stubBuilder{}
	if err := RegisterProvider("stub", builder); err != nil {
		t.Fatalf("RegisterProvider returned error: %v", err)
	}

	got, err := GetProvider("stub")
	if err != nil {
		t.Fatalf("GetProvider returned error: %v", err)
	}
	if got == nil {
		t.Fatal("GetProvider returned nil builder")
	}
}

func TestRegisterProviderRejectsInvalidArgument(t *testing.T) {
	tests := []struct {
		name    string
		driver  string
		builder ProviderBuilder
	}{
		{
			name:    "empty driver",
			driver:  "",
			builder: stubBuilder{},
		},
		{
			name:    "nil builder",
			driver:  "stub",
			builder: nil,
		},
		{
			name:   "typed nil builder",
			driver: "stub",
			builder: func() ProviderBuilder {
				var builder *nilBuilder
				return builder
			}(),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resetRegistryForTest()
			t.Cleanup(resetRegistryForTest)

			err := RegisterProvider(tt.driver, tt.builder)
			if !errors.Is(err, ErrInvalidArgument) {
				t.Fatalf("expected ErrInvalidArgument, got %v", err)
			}
		})
	}
}

func TestRegisterProviderRejectsDuplicateDriver(t *testing.T) {
	resetRegistryForTest()
	t.Cleanup(resetRegistryForTest)

	builder := stubBuilder{}
	if err := RegisterProvider("stub", builder); err != nil {
		t.Fatalf("first RegisterProvider returned error: %v", err)
	}

	err := RegisterProvider("stub", builder)
	if !errors.Is(err, ErrProviderAlreadyRegistered) {
		t.Fatalf("expected ErrProviderAlreadyRegistered, got %v", err)
	}
}

func TestGetProviderReturnsNotFound(t *testing.T) {
	resetRegistryForTest()
	t.Cleanup(resetRegistryForTest)

	_, err := GetProvider("missing")
	if !errors.Is(err, ErrProviderNotFound) {
		t.Fatalf("expected ErrProviderNotFound, got %v", err)
	}
}

func TestGetProviderRejectsEmptyDriver(t *testing.T) {
	resetRegistryForTest()
	t.Cleanup(resetRegistryForTest)

	_, err := GetProvider("")
	if !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("expected ErrInvalidArgument, got %v", err)
	}
}
