package yunpian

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
		"api_key": "key",
		"templates": map[string]any{
			"alert": map[string]any{"id": 9007199254740993, "var_mapping": map[string]any{"#code#": "code"}},
		},
	}

	got, err := toConfig(payload)
	if err != nil {
		t.Fatalf("toConfig returned error for an agnostic payload: %v", err)
	}
	want := Config{
		APIKey:    "key",
		Templates: map[string]Template{"alert": {ID: 9007199254740993, VarMapping: map[string]string{"#code#": "code"}}},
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
