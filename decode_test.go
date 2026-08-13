package smsprovider_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	smsprovider "github.com/gtkit/smsx"
)

// decodeTemplate mirrors the shape real provider templates use: a nested struct held in a
// map, with a mix of scalar kinds.
type decodeTemplate struct {
	ID         int64             `json:"id"`
	SignName   string            `json:"sign_name"`
	ParamOrder []string          `json:"param_order"`
	VarMapping map[string]string `json:"var_mapping"`
}

// decodeConfig mirrors a provider config, including the duration field that json cannot
// decode from string form on its own.
type decodeConfig struct {
	AccessKeyID string                    `json:"access_key_id"`
	Timeout     time.Duration             `json:"timeout"`
	Templates   map[string]decodeTemplate `json:"templates"`
}

func TestDecodeConfigReturnsTypedInputUnchanged(t *testing.T) {
	t.Parallel()

	want := decodeConfig{AccessKeyID: "key", Timeout: 5 * time.Second}

	got, err := smsprovider.DecodeConfig[decodeConfig](want)
	if err != nil {
		t.Fatalf("DecodeConfig returned error for a typed config: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("DecodeConfig = %+v, want %+v", got, want)
	}

	gotPtr, err := smsprovider.DecodeConfig[decodeConfig](&want)
	if err != nil {
		t.Fatalf("DecodeConfig returned error for a config pointer: %v", err)
	}
	if !reflect.DeepEqual(gotPtr, want) {
		t.Fatalf("DecodeConfig = %+v, want %+v", gotPtr, want)
	}
}

func TestDecodeConfigRejectsNilPointer(t *testing.T) {
	t.Parallel()

	var nilCfg *decodeConfig

	_, err := smsprovider.DecodeConfig[decodeConfig](nilCfg)
	if !errors.Is(err, smsprovider.ErrInvalidConfig) {
		t.Fatalf("error = %v, want ErrInvalidConfig", err)
	}
}

// TestDecodeConfigDecodesPayload is the case the whole capability exists for: building a
// provider config without importing the provider package.
func TestDecodeConfigDecodesPayload(t *testing.T) {
	t.Parallel()

	payload := map[string]any{
		"access_key_id": "key",
		"templates": map[string]any{
			"alert": map[string]any{
				"id":          123,
				"sign_name":   "ACME",
				"param_order": []any{"code", "ttl"},
				"var_mapping": map[string]any{"code": "1"},
			},
		},
	}

	got, err := smsprovider.DecodeConfig[decodeConfig](payload)
	if err != nil {
		t.Fatalf("DecodeConfig returned error: %v", err)
	}
	if got.AccessKeyID != "key" {
		t.Fatalf("access_key_id = %q, want %q", got.AccessKeyID, "key")
	}
	tpl, ok := got.Templates["alert"]
	if !ok {
		t.Fatal("templates lost the 'alert' entry")
	}
	if tpl.ID != 123 || tpl.SignName != "ACME" {
		t.Fatalf("template = %+v, want id 123 and sign name ACME", tpl)
	}
	if len(tpl.ParamOrder) != 2 || tpl.ParamOrder[0] != "code" {
		t.Fatalf("param_order = %v, want [code ttl]", tpl.ParamOrder)
	}
	if tpl.VarMapping["code"] != "1" {
		t.Fatalf("var_mapping = %v, want code->1", tpl.VarMapping)
	}
}

// TestDecodeConfigPreservesLargeIntegers guards the json.Number path.
//
// Decoding through float64 would silently round template IDs above 2^53 — a wrong ID that
// still looks valid, failing only at send time against the vendor API.
func TestDecodeConfigPreservesLargeIntegers(t *testing.T) {
	t.Parallel()

	const largeID int64 = 9007199254740993 // 2^53 + 1, not representable as float64

	payload := map[string]any{
		"templates": map[string]any{
			"alert": map[string]any{"id": largeID},
		},
	}

	got, err := smsprovider.DecodeConfig[decodeConfig](payload)
	if err != nil {
		t.Fatalf("DecodeConfig returned error: %v", err)
	}
	if got.Templates["alert"].ID != largeID {
		t.Fatalf("template id = %d, want %d", got.Templates["alert"].ID, largeID)
	}
}

// TestDecodeConfigDoesNotMutateCaller guards against rewriting the caller's map.
//
// Callers commonly reuse one config map across routes; mutating it in place would make the
// second use behave differently from the first.
func TestDecodeConfigDoesNotMutateCaller(t *testing.T) {
	t.Parallel()

	payload := map[string]any{"timeout": "30s"}

	if _, err := smsprovider.DecodeConfig[decodeConfig](payload); err != nil {
		t.Fatalf("DecodeConfig returned error: %v", err)
	}
	if payload["timeout"] != "30s" {
		t.Fatalf("caller payload was mutated: timeout = %v, want %q", payload["timeout"], "30s")
	}
}

func TestDecodeConfigRejectsUnknownKey(t *testing.T) {
	t.Parallel()

	payload := map[string]any{"access_key_id": "key", "acces_secret": "typo"}

	_, err := smsprovider.DecodeConfig[decodeConfig](payload)
	if !errors.Is(err, smsprovider.ErrInvalidConfig) {
		t.Fatalf("error = %v, want ErrInvalidConfig", err)
	}
	// The offending key must appear, otherwise the caller cannot find the typo.
	if !strings.Contains(err.Error(), "acces_secret") {
		t.Fatalf("error must name the unknown key, got: %v", err)
	}
}

func TestDecodeConfigRejectsUnsupportedType(t *testing.T) {
	t.Parallel()

	_, err := smsprovider.DecodeConfig[decodeConfig]("not a config")
	if !errors.Is(err, smsprovider.ErrInvalidConfig) {
		t.Fatalf("error = %v, want ErrInvalidConfig", err)
	}
}

func TestDecodeConfigDuration(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		value   any
		want    time.Duration
		wantErr bool
	}{
		{name: "string form", value: "30s", want: 30 * time.Second},
		{name: "string form with units", value: "1h30m", want: 90 * time.Minute},
		{name: "nanosecond form", value: int64(1500), want: 1500 * time.Nanosecond},
		{name: "zero string", value: "0s", want: 0},
		{name: "malformed string", value: "30 seconds", wantErr: true},
		{name: "empty string", value: "", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := smsprovider.DecodeConfig[decodeConfig](map[string]any{"timeout": tt.value})
			if tt.wantErr {
				if !errors.Is(err, smsprovider.ErrInvalidConfig) {
					t.Fatalf("error = %v, want ErrInvalidConfig", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("DecodeConfig returned error: %v", err)
			}
			if got.Timeout != tt.want {
				t.Fatalf("timeout = %v, want %v", got.Timeout, tt.want)
			}
		})
	}
}
