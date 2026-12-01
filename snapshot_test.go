package smsprovider

import (
	"errors"
	"testing"
)

func TestRouterSnapshotsReusedMap(t *testing.T) {
	resetRegistryForTest()
	t.Cleanup(resetRegistryForTest)
	if err := RegisterProvider("stub", &countingBuilder{}); err != nil {
		t.Fatal(err)
	}

	template := map[string]string{"id": "v1"}
	payload := map[string]any{"templates": []any{template}, "number": int64(9007199254740993)}
	cfg := Config{Default: "main", Providers: map[string]ProviderConfig{
		"main":   {Driver: "stub", Config: payload},
		"backup": {Driver: "stub"},
	}}
	router, err := NewRouter(cfg)
	if err != nil {
		t.Fatal(err)
	}
	main, err := router.GetClient(t.Context(), "main")
	if err != nil {
		t.Fatal(err)
	}
	backup, err := router.GetClient(t.Context(), "backup")
	if err != nil {
		t.Fatal(err)
	}

	template["id"] = "v2"
	first := router.cfg.Providers["main"].Config.(map[string]any)
	if got := first["templates"].([]any)[0].(map[string]string)["id"]; got != "v1" {
		t.Errorf("initial template = %q, want v1", got)
	}
	if err := router.UpdateConfig(cfg); err != nil {
		t.Fatal(err)
	}
	payload["templates"].([]any)[0] = map[string]string{"id": "v3"}
	updated := router.cfg.Providers["main"].Config.(map[string]any)
	if got := updated["templates"].([]any)[0].(map[string]string)["id"]; got != "v2" {
		t.Errorf("updated template = %q, want v2", got)
	}
	if got := updated["number"]; got != int64(9007199254740993) {
		t.Errorf("number = %v (%T), want exact int64", got, got)
	}
	if got, err := router.GetClient(t.Context(), "main"); err != nil || got == main {
		t.Errorf("changed route did not rebuild: %v", err)
	}
	if got, err := router.GetClient(t.Context(), "backup"); err != nil || got != backup {
		t.Errorf("unchanged route lost its client: %v", err)
	}
}

func TestRouterRejectsTypedNilWithoutReconfiguring(t *testing.T) {
	t.Parallel()
	valid := Config{Default: "main", Providers: map[string]ProviderConfig{"main": {Driver: "stub"}}}
	invalid := Config{Default: "other", Providers: map[string]ProviderConfig{
		"other": {Driver: "stub", Config: (*snapshotConfig)(nil)},
	}}
	if _, err := NewRouter(invalid); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("NewRouter error = %v, want ErrInvalidConfig", err)
	}
	router, err := NewRouter(valid)
	if err != nil {
		t.Fatal(err)
	}
	if err := router.UpdateConfig(invalid); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("UpdateConfig error = %v, want ErrInvalidConfig", err)
	}
	if got := router.cfg.Default; got != "main" {
		t.Errorf("accepted default = %q, want main", got)
	}
}

func TestMapSnapshotHandlesCyclesAndArrays(t *testing.T) {
	t.Parallel()
	values := []string{"original"}
	payload := map[string]any{"values": [1][]string{values}}
	payload["self"] = payload
	snapshot := cloneProviderRuntimeConfig(payload).(map[string]any)
	values[0] = "changed"
	if got := snapshot["self"].(map[string]any)["values"].([1][]string)[0][0]; got != "original" {
		t.Errorf("cloned nested value = %q, want original", got)
	}
}
