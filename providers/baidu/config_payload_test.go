package baidu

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
		"access_key_id":     "id",
		"secret_access_key": "secret",
		"endpoint":          "https://smsv3.bj.baidubce.com",
		"templates": map[string]any{
			"alert": map[string]any{"id": "sms-tmpl-1", "signature_id": "sig-1"},
		},
	}

	got, err := toConfig(payload)
	if err != nil {
		t.Fatalf("toConfig returned error for an agnostic payload: %v", err)
	}
	want := Config{
		AccessKeyID:     "id",
		SecretAccessKey: "secret",
		Endpoint:        "https://smsv3.bj.baidubce.com",
		Templates:       map[string]Template{"alert": {ID: "sms-tmpl-1", SignatureID: "sig-1"}},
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
