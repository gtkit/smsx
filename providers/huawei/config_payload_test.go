package huawei

import (
	"errors"
	"reflect"
	"testing"
	"time"

	smsprovider "github.com/gtkit/smsx"
)

// TestToConfigAcceptsAgnosticPayload checks that a caller can configure this provider
// without importing this package: the payload below is plain data, of the shape a service
// would read from its own config file.
func TestToConfigAcceptsAgnosticPayload(t *testing.T) {
	payload := map[string]any{
		"app_key":    "key",
		"app_secret": "secret",
		// Duration in string form: encoding/json cannot do this on its own, so it proves
		// the core decoder's duration pre-pass is wired in.
		"timeout": "30s",
		"templates": map[string]any{
			"alert": map[string]any{"id": "1", "channel": "ch", "param_order": []any{"code"}},
		},
	}

	got, err := toConfig(payload)
	if err != nil {
		t.Fatalf("toConfig returned error for an agnostic payload: %v", err)
	}
	want := Config{
		AppKey:    "key",
		AppSecret: "secret",
		Timeout:   30 * time.Second,
		Templates: map[string]Template{"alert": {ID: "1", Channel: "ch", ParamOrder: []string{"code"}}},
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
