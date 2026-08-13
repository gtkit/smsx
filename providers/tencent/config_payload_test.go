package tencent

import (
	"errors"
	"reflect"
	"testing"

	smsprovider "github.com/gtkit/smsx"
)

// TestToConfigAcceptsAgnosticPayload checks that a caller can configure this provider
// without importing this package: the payload below is plain data, of the shape a service
// would read from its own config file.
func TestToConfigAcceptsAgnosticPayload(t *testing.T) {
	payload := map[string]any{
		"secret_id":         "id",
		"secret_key":        "key",
		"region":            "ap-guangzhou",
		"sdk_app_id":        "1400000000",
		"default_sign_name": "ACME",
		"templates": map[string]any{
			"alert": map[string]any{"id": "1234", "sign_name": "ACME", "param_order": []any{"code"}},
		},
	}

	got, err := toConfig(payload)
	if err != nil {
		t.Fatalf("toConfig returned error for an agnostic payload: %v", err)
	}
	want := Config{
		SecretID:        "id",
		SecretKey:       "key",
		Region:          "ap-guangzhou",
		SDKAppID:        "1400000000",
		DefaultSignName: "ACME",
		Templates:       map[string]Template{"alert": {ID: "1234", SignName: "ACME", ParamOrder: []string{"code"}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("toConfig = %+v, want %+v", got, want)
	}
}

func TestToConfigRejectsUnknownPayloadKey(t *testing.T) {
	_, err := toConfig(map[string]any{"definitely_not_a_field": "x"})
	if !errors.Is(err, smsprovider.ErrInvalidConfig) {
		t.Fatalf("error = %v, want ErrInvalidConfig", err)
	}
}
