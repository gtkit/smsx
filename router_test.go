package smsprovider

import (
	"context"
	"errors"
	"maps"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type countingBuilder struct {
	calls atomic.Int64
}

func (b *countingBuilder) Build(cfg any) (SMSClient, error) {
	id := b.calls.Add(1)
	return &recordingClient{id: id}, nil
}

type sendCall struct {
	phone      string
	templateID string
	params     map[string]string
}

type recordingClient struct {
	id    int64
	mu    sync.Mutex
	calls []sendCall
}

func (c *recordingClient) Send(ctx context.Context, phone string, templateID string, params map[string]string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.calls = append(c.calls, sendCall{
		phone:      phone,
		templateID: templateID,
		params:     maps.Clone(params),
	})
	return nil
}

type snapshotConfig struct {
	Templates map[string]string
}

func (c snapshotConfig) CloneSMSProviderConfig() any {
	return snapshotConfig{
		Templates: maps.Clone(c.Templates),
	}
}

type snapshotBuilder struct {
	mu      sync.Mutex
	configs []snapshotConfig
}

func (b *snapshotBuilder) Build(cfg any) (SMSClient, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.configs = append(b.configs, cfg.(snapshotConfig))
	return &recordingClient{}, nil
}

func (b *snapshotBuilder) buildCount() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.configs)
}

func (b *snapshotBuilder) configAt(index int) snapshotConfig {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.configs[index]
}

type blockingBuilder struct {
	entered chan struct{}
	release chan struct{}
	calls   atomic.Int64
}

func (b *blockingBuilder) Build(cfg any) (SMSClient, error) {
	b.calls.Add(1)
	b.entered <- struct{}{}
	<-b.release
	return &recordingClient{id: 1}, nil
}

func TestNewRouterRejectsInvalidConfig(t *testing.T) {
	_, err := NewRouter(Config{
		Default: "missing",
	})
	if !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig, got %v", err)
	}
}

func TestRouterGetClientCachesBuiltClient(t *testing.T) {
	resetRegistryForTest()
	t.Cleanup(resetRegistryForTest)

	builder := &countingBuilder{}
	if err := RegisterProvider("stub", builder); err != nil {
		t.Fatalf("RegisterProvider returned error: %v", err)
	}

	router, err := NewRouter(Config{
		Default: "primary",
		Providers: map[string]ProviderConfig{
			"primary": {
				Driver: "stub",
				Config: "v1",
			},
		},
	})
	if err != nil {
		t.Fatalf("NewRouter returned error: %v", err)
	}

	first, err := router.GetClient(t.Context(), "")
	if err != nil {
		t.Fatalf("first GetClient returned error: %v", err)
	}

	second, err := router.GetClient(t.Context(), "primary")
	if err != nil {
		t.Fatalf("second GetClient returned error: %v", err)
	}

	if first != second {
		t.Fatal("expected cached client to be reused")
	}
	if builder.calls.Load() != 1 {
		t.Fatalf("expected builder to run once, got %d", builder.calls.Load())
	}
}

func TestRouterUpdateConfigInvalidatesOnlyChangedRoutes(t *testing.T) {
	resetRegistryForTest()
	t.Cleanup(resetRegistryForTest)

	builder := &countingBuilder{}
	if err := RegisterProvider("stub", builder); err != nil {
		t.Fatalf("RegisterProvider returned error: %v", err)
	}

	router, err := NewRouter(Config{
		Providers: map[string]ProviderConfig{
			"primary": {Driver: "stub", Config: "v1"},
			"backup":  {Driver: "stub", Config: "v1"},
		},
	})
	if err != nil {
		t.Fatalf("NewRouter returned error: %v", err)
	}

	primaryBefore, err := router.GetClient(t.Context(), "primary")
	if err != nil {
		t.Fatalf("GetClient(primary) returned error: %v", err)
	}
	backupBefore, err := router.GetClient(t.Context(), "backup")
	if err != nil {
		t.Fatalf("GetClient(backup) returned error: %v", err)
	}

	if err := router.UpdateConfig(Config{
		Providers: map[string]ProviderConfig{
			"primary": {Driver: "stub", Config: "v2"},
			"backup":  {Driver: "stub", Config: "v1"},
		},
	}); err != nil {
		t.Fatalf("UpdateConfig returned error: %v", err)
	}

	primaryAfter, err := router.GetClient(t.Context(), "primary")
	if err != nil {
		t.Fatalf("GetClient(primary) after update returned error: %v", err)
	}
	backupAfter, err := router.GetClient(t.Context(), "backup")
	if err != nil {
		t.Fatalf("GetClient(backup) after update returned error: %v", err)
	}

	if primaryBefore == primaryAfter {
		t.Fatal("expected primary client to be rebuilt")
	}
	if backupBefore != backupAfter {
		t.Fatal("expected backup client to stay cached")
	}
	if builder.calls.Load() != 3 {
		t.Fatalf("expected builder to run three times total, got %d", builder.calls.Load())
	}
}

func TestRouterRegisterInjectsClient(t *testing.T) {
	router, err := NewRouter(Config{})
	if err != nil {
		t.Fatalf("NewRouter returned error: %v", err)
	}

	manual := &recordingClient{id: 99}
	if err := router.Register("manual", manual); err != nil {
		t.Fatalf("Register returned error: %v", err)
	}

	got, err := router.GetClient(t.Context(), "manual")
	if err != nil {
		t.Fatalf("GetClient returned error: %v", err)
	}
	if got != manual {
		t.Fatal("expected injected client to be returned")
	}
}

func TestRouterSendUsesResolvedClient(t *testing.T) {
	resetRegistryForTest()
	t.Cleanup(resetRegistryForTest)

	builder := &countingBuilder{}
	if err := RegisterProvider("stub", builder); err != nil {
		t.Fatalf("RegisterProvider returned error: %v", err)
	}

	router, err := NewRouter(Config{
		Default: "primary",
		Providers: map[string]ProviderConfig{
			"primary": {Driver: "stub", Config: "v1"},
		},
	})
	if err != nil {
		t.Fatalf("NewRouter returned error: %v", err)
	}

	if err := router.Send(t.Context(), "", "13800000000", "login_code", map[string]string{"code": "123456"}); err != nil {
		t.Fatalf("Send returned error: %v", err)
	}

	got, err := router.GetClient(t.Context(), "primary")
	if err != nil {
		t.Fatalf("GetClient returned error: %v", err)
	}

	client := got.(*recordingClient)
	if len(client.calls) != 1 {
		t.Fatalf("expected one send call, got %d", len(client.calls))
	}
	if client.calls[0].templateID != "login_code" {
		t.Fatalf("expected template login_code, got %s", client.calls[0].templateID)
	}
}

func TestRouterNewRouterSnapshotsProviderConfig(t *testing.T) {
	resetRegistryForTest()
	t.Cleanup(resetRegistryForTest)

	builder := &snapshotBuilder{}
	if err := RegisterProvider("snapshot", builder); err != nil {
		t.Fatalf("RegisterProvider returned error: %v", err)
	}

	templates := map[string]string{"login_code": "v1"}
	router, err := NewRouter(Config{
		Providers: map[string]ProviderConfig{
			"primary": {
				Driver: "snapshot",
				Config: snapshotConfig{Templates: templates},
			},
		},
	})
	if err != nil {
		t.Fatalf("NewRouter returned error: %v", err)
	}

	templates["login_code"] = "mutated"

	if _, err := router.GetClient(t.Context(), "primary"); err != nil {
		t.Fatalf("GetClient returned error: %v", err)
	}

	if got := builder.configAt(0).Templates["login_code"]; got != "v1" {
		t.Fatalf("expected cloned config snapshot to preserve v1, got %q", got)
	}
}

func TestRouterUpdateConfigSnapshotsProviderConfig(t *testing.T) {
	resetRegistryForTest()
	t.Cleanup(resetRegistryForTest)

	builder := &snapshotBuilder{}
	if err := RegisterProvider("snapshot", builder); err != nil {
		t.Fatalf("RegisterProvider returned error: %v", err)
	}

	router, err := NewRouter(Config{
		Providers: map[string]ProviderConfig{
			"primary": {
				Driver: "snapshot",
				Config: snapshotConfig{Templates: map[string]string{"login_code": "v1"}},
			},
		},
	})
	if err != nil {
		t.Fatalf("NewRouter returned error: %v", err)
	}

	if _, err := router.GetClient(t.Context(), "primary"); err != nil {
		t.Fatalf("initial GetClient returned error: %v", err)
	}

	templates := map[string]string{"login_code": "v2"}
	if err := router.UpdateConfig(Config{
		Providers: map[string]ProviderConfig{
			"primary": {
				Driver: "snapshot",
				Config: snapshotConfig{Templates: templates},
			},
		},
	}); err != nil {
		t.Fatalf("UpdateConfig returned error: %v", err)
	}

	templates["login_code"] = "mutated"

	if _, err := router.GetClient(t.Context(), "primary"); err != nil {
		t.Fatalf("GetClient after UpdateConfig returned error: %v", err)
	}

	if got := builder.buildCount(); got != 2 {
		t.Fatalf("expected builder to run twice, got %d", got)
	}
	if got := builder.configAt(1).Templates["login_code"]; got != "v2" {
		t.Fatalf("expected updated cloned config snapshot to preserve v2, got %q", got)
	}
}

func TestRouterGetClientDeduplicatesConcurrentBuilds(t *testing.T) {
	resetRegistryForTest()
	t.Cleanup(resetRegistryForTest)

	builder := &blockingBuilder{
		entered: make(chan struct{}, 8),
		release: make(chan struct{}),
	}
	if err := RegisterProvider("blocking", builder); err != nil {
		t.Fatalf("RegisterProvider returned error: %v", err)
	}

	router, err := NewRouter(Config{
		Providers: map[string]ProviderConfig{
			"primary": {
				Driver: "blocking",
				Config: struct{}{},
			},
		},
	})
	if err != nil {
		t.Fatalf("NewRouter returned error: %v", err)
	}

	const workers = 4
	results := make(chan SMSClient, workers)
	errs := make(chan error, workers)

	for range workers {
		go func() {
			client, err := router.GetClient(t.Context(), "primary")
			if err != nil {
				errs <- err
				return
			}
			results <- client
		}()
	}

	<-builder.entered

	select {
	case <-builder.entered:
		t.Fatal("expected only one in-flight build for the route")
	case <-time.After(100 * time.Millisecond):
	}

	close(builder.release)

	var first SMSClient
	for i := 0; i < workers; i++ {
		select {
		case err := <-errs:
			t.Fatalf("GetClient returned error: %v", err)
		case client := <-results:
			if first == nil {
				first = client
				continue
			}
			if client != first {
				t.Fatal("expected all concurrent callers to observe the same cached client")
			}
		}
	}

	if got := builder.calls.Load(); got != 1 {
		t.Fatalf("expected exactly one build call, got %d", got)
	}
}
