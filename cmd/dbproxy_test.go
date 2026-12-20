package cmd

import (
	"context"
	"errors"
	"testing"

	"github.com/zzqDeco/shadiff/internal/capture/dbhook"
	"github.com/zzqDeco/shadiff/internal/config"
	"github.com/zzqDeco/shadiff/internal/model"
)

type fakeDBHook struct {
	startErr     error
	flushErr     error
	stopped      bool
	sideEffects  chan model.SideEffect
	startInvoked bool
	flushInvoked bool
}

func (f *fakeDBHook) Start(ctx context.Context) error {
	f.startInvoked = true
	return f.startErr
}

func (f *fakeDBHook) Stop() error {
	f.stopped = true
	if f.sideEffects != nil {
		close(f.sideEffects)
	}
	return nil
}

func (f *fakeDBHook) Flush(_ context.Context) error {
	f.flushInvoked = true
	return f.flushErr
}

func (f *fakeDBHook) SideEffects() <-chan model.SideEffect {
	return f.sideEffects
}

func (f *fakeDBHook) Type() string { return "fake" }

func TestParseDBProxySpec(t *testing.T) {
	proxy, err := parseDBProxySpec("redis://:16379->127.0.0.1:6379")
	if err != nil {
		t.Fatalf("parseDBProxySpec() error: %v", err)
	}
	if proxy.Type != "redis" || proxy.ListenAddr != ":16379" || proxy.TargetAddr != "127.0.0.1:6379" {
		t.Fatalf("unexpected proxy: %+v", proxy)
	}
}

func TestParseDBProxySpec_Invalid(t *testing.T) {
	invalidSpecs := []string{
		"not-valid",
		"mysql://missing-arrow",
		"sqlite://:1234->127.0.0.1:5678",
		"mysql://->127.0.0.1:3306",
		"mysql://:13306->",
	}
	for _, spec := range invalidSpecs {
		if _, err := parseDBProxySpec(spec); err == nil {
			t.Fatalf("expected invalid db proxy %q to return an error", spec)
		}
	}
}

func TestResolveRecordDBProxies_UsesConfigWhenFlagUnchanged(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Capture.DBProxies = []config.DBProxyConfig{
		{Type: "postgres", ListenAddr: ":15432", TargetAddr: "127.0.0.1:5432"},
	}

	proxies, err := resolveRecordDBProxies(false, nil, cfg)
	if err != nil {
		t.Fatalf("resolveRecordDBProxies() error: %v", err)
	}
	if len(proxies) != 1 || proxies[0].Type != "postgres" {
		t.Fatalf("unexpected proxies: %+v", proxies)
	}
}

func TestResolveReplayDBProxies_UsesConfigWhenFlagUnchanged(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Replay.DBProxies = []config.DBProxyConfig{
		{Type: "postgres", ListenAddr: ":15433", TargetAddr: "127.0.0.1:5432"},
	}

	proxies, err := resolveReplayDBProxies(false, nil, cfg)
	if err != nil {
		t.Fatalf("resolveReplayDBProxies() error: %v", err)
	}
	if len(proxies) != 1 || proxies[0].Type != "postgres" {
		t.Fatalf("unexpected proxies: %+v", proxies)
	}
}

func TestResolveReplayDBProxies_FlagsOverrideConfig(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Replay.DBProxies = []config.DBProxyConfig{
		{Type: "postgres", ListenAddr: ":15433", TargetAddr: "127.0.0.1:5432"},
	}

	proxies, err := resolveReplayDBProxies(true, []string{"mysql://:13307->127.0.0.1:3306"}, cfg)
	if err != nil {
		t.Fatalf("resolveReplayDBProxies() error: %v", err)
	}
	if len(proxies) != 1 || proxies[0].Type != "mysql" {
		t.Fatalf("unexpected proxies: %+v", proxies)
	}
}

func TestStartDBHooks_StopsStartedHooksOnError(t *testing.T) {
	first := &fakeDBHook{sideEffects: make(chan model.SideEffect)}
	expectedErr := errors.New("boom")

	oldFactory := newDBHook
	defer func() { newDBHook = oldFactory }()

	callCount := 0
	newDBHook = func(cfg dbhook.Config) (dbhook.DBHook, error) {
		callCount++
		if callCount == 1 {
			return first, nil
		}
		return nil, expectedErr
	}

	sink := make(chan model.SideEffect, 1)

	_, err := startDBHooks(context.Background(), sink, []config.DBProxyConfig{
		{Type: "mysql", ListenAddr: ":1", TargetAddr: ":2"},
		{Type: "postgres", ListenAddr: ":3", TargetAddr: ":4"},
	})
	if !errors.Is(err, expectedErr) {
		t.Fatalf("startDBHooks() error = %v, want %v", err, expectedErr)
	}
	if !first.startInvoked {
		t.Fatal("expected first hook start to be invoked")
	}
	if !first.stopped {
		t.Fatal("expected already-started hook to be stopped on error")
	}
}
