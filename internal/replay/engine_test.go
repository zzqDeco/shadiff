package replay

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/zzqDeco/shadiff/internal/model"
	"github.com/zzqDeco/shadiff/internal/storage"
)

type fakeEngineFlusher struct {
	flush func(context.Context) error
}

func (f fakeEngineFlusher) Flush(ctx context.Context) error {
	if f.flush == nil {
		return nil
	}
	return f.flush(ctx)
}

func newReplayStore(t *testing.T) (*storage.FileStore, *model.Session) {
	t.Helper()

	store, err := storage.NewFileStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewFileStore() error: %v", err)
	}
	session := &model.Session{Name: "replay", Status: model.SessionRecording}
	if err := store.Create(session); err != nil {
		t.Fatalf("Create() error: %v", err)
	}
	return store, session
}

func TestEngineRun_SavesReplayRecords(t *testing.T) {
	store, session := newReplayStore(t)
	original := &model.Record{
		ID:        "orig-1",
		SessionID: session.ID,
		Sequence:  1,
		Request: model.HTTPRequest{
			Method: "GET",
			Path:   "/hello",
		},
	}
	if err := store.AppendRecord(session.ID, original); err != nil {
		t.Fatalf("AppendRecord() error: %v", err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte("ok"))
	}))
	defer server.Close()

	engine := NewEngine(store, EngineConfig{
		SessionID: session.ID,
		TargetURL: server.URL,
	})
	results, err := engine.Run()
	if err != nil {
		t.Fatalf("Run() error: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("len(results) = %d, want 1", len(results))
	}

	replays, err := store.ListReplayRecords(session.ID)
	if err != nil {
		t.Fatalf("ListReplayRecords() error: %v", err)
	}
	if len(replays) != 1 {
		t.Fatalf("len(replays) = %d, want 1", len(replays))
	}
	if replays[0].Response.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d, want %d", replays[0].Response.StatusCode, http.StatusCreated)
	}
}

func TestEngineRun_EmptySessionReturnsError(t *testing.T) {
	store, session := newReplayStore(t)
	engine := NewEngine(store, EngineConfig{
		SessionID: session.ID,
		TargetURL: "http://example.com",
	})

	if _, err := engine.Run(); err == nil {
		t.Fatal("expected empty session to return an error")
	}
}

func TestEngineRun_PersistsFailedReplayRecords(t *testing.T) {
	store, session := newReplayStore(t)
	original := &model.Record{
		ID:        "orig-1",
		SessionID: session.ID,
		Sequence:  1,
		Request: model.HTTPRequest{
			Method: "GET",
			Path:   "/hello",
		},
	}
	if err := store.AppendRecord(session.ID, original); err != nil {
		t.Fatalf("AppendRecord() error: %v", err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	targetURL := server.URL
	server.Close()

	engine := NewEngine(store, EngineConfig{
		SessionID: session.ID,
		TargetURL: targetURL,
		Timeout:   100 * time.Millisecond,
	})
	results, err := engine.Run()
	if err != nil {
		t.Fatalf("Run() error: %v", err)
	}
	if len(results) != 1 || results[0].Error == nil {
		t.Fatalf("unexpected replay results: %+v", results)
	}

	replays, err := store.ListReplayRecords(session.ID)
	if err != nil {
		t.Fatalf("ListReplayRecords() error: %v", err)
	}
	if len(replays) != 1 {
		t.Fatalf("len(replays) = %d, want 1", len(replays))
	}
	if replays[0].Error == "" {
		t.Fatal("expected persisted replay record to include error")
	}
}

func TestEngineRun_AttachesReplayDBSideEffects(t *testing.T) {
	store, session := newReplayStore(t)
	original := &model.Record{
		ID:        "orig-1",
		SessionID: session.ID,
		Sequence:  1,
		Request: model.HTTPRequest{
			Method: "GET",
			Path:   "/hello",
		},
	}
	if err := store.AppendRecord(session.ID, original); err != nil {
		t.Fatalf("AppendRecord() error: %v", err)
	}

	sideEffects := make(chan model.SideEffect, 4)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sideEffects <- model.NewSQLSideEffect("mysql", "SELECT 1", time.Now().UnixMilli())
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte("ok"))
	}))
	defer server.Close()

	engine := NewEngine(store, EngineConfig{
		SessionID:    session.ID,
		TargetURL:    server.URL,
		SideEffectCh: sideEffects,
	})
	results, err := engine.Run()
	if err != nil {
		t.Fatalf("Run() error: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("len(results) = %d, want 1", len(results))
	}
	if len(results[0].Replayed.SideEffects) != 1 {
		t.Fatalf("replayed sideEffects len = %d, want 1", len(results[0].Replayed.SideEffects))
	}

	replays, err := store.ListReplayRecords(session.ID)
	if err != nil {
		t.Fatalf("ListReplayRecords() error: %v", err)
	}
	if len(replays) != 1 || len(replays[0].SideEffects) != 1 {
		t.Fatalf("persisted replay sideEffects = %+v", replays)
	}
}

func TestEngineRun_FlushesReplaySideEffectsBeforeWindowClose(t *testing.T) {
	store, session := newReplayStore(t)
	original := &model.Record{
		ID:        "orig-1",
		SessionID: session.ID,
		Sequence:  1,
		Request: model.HTTPRequest{
			Method: "GET",
			Path:   "/hello",
		},
	}
	if err := store.AppendRecord(session.ID, original); err != nil {
		t.Fatalf("AppendRecord() error: %v", err)
	}

	var (
		mu         sync.Mutex
		lateEffect model.SideEffect
	)
	sideEffects := make(chan model.SideEffect, 4)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		lateEffect = model.NewSQLSideEffect("mysql", "SELECT late", time.Now().UnixMilli())
		mu.Unlock()
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte("ok"))
	}))
	defer server.Close()

	engine := NewEngine(store, EngineConfig{
		SessionID:    session.ID,
		TargetURL:    server.URL,
		SideEffectCh: sideEffects,
		Flusher: fakeEngineFlusher{flush: func(ctx context.Context) error {
			mu.Lock()
			effect := lateEffect
			mu.Unlock()
			sideEffects <- effect
			return nil
		}},
		FlushTimeout: 50 * time.Millisecond,
	})
	results, err := engine.Run()
	if err != nil {
		t.Fatalf("Run() error: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("len(results) = %d, want 1", len(results))
	}
	if len(results[0].Replayed.SideEffects) != 1 {
		t.Fatalf("replayed sideEffects len = %d, want 1", len(results[0].Replayed.SideEffects))
	}
	if results[0].Replayed.SideEffects[0].SQL().Query != "SELECT late" {
		t.Fatalf("side effect query = %q, want %q", results[0].Replayed.SideEffects[0].SQL().Query, "SELECT late")
	}
}

func TestEngineRun_FlushTimeoutDoesNotFailReplay(t *testing.T) {
	store, session := newReplayStore(t)
	original := &model.Record{
		ID:        "orig-1",
		SessionID: session.ID,
		Sequence:  1,
		Request: model.HTTPRequest{
			Method: "GET",
			Path:   "/hello",
		},
	}
	if err := store.AppendRecord(session.ID, original); err != nil {
		t.Fatalf("AppendRecord() error: %v", err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte("ok"))
	}))
	defer server.Close()

	engine := NewEngine(store, EngineConfig{
		SessionID:    session.ID,
		TargetURL:    server.URL,
		SideEffectCh: make(chan model.SideEffect, 1),
		Flusher: fakeEngineFlusher{flush: func(ctx context.Context) error {
			<-ctx.Done()
			return ctx.Err()
		}},
		FlushTimeout: time.Millisecond,
	})
	results, err := engine.Run()
	if err != nil {
		t.Fatalf("Run() error: %v", err)
	}
	if len(results) != 1 || results[0].Error != nil {
		t.Fatalf("unexpected replay results: %+v", results)
	}
}

func TestEngineRun_AttributesSideEffectTimestampedDuringFlush(t *testing.T) {
	store, session := newReplayStore(t)
	original := &model.Record{
		ID:        "orig-1",
		SessionID: session.ID,
		Sequence:  1,
		Request: model.HTTPRequest{
			Method: "GET",
			Path:   "/hello",
		},
	}
	if err := store.AppendRecord(session.ID, original); err != nil {
		t.Fatalf("AppendRecord() error: %v", err)
	}

	sideEffects := make(chan model.SideEffect, 4)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer server.Close()

	engine := NewEngine(store, EngineConfig{
		SessionID:    session.ID,
		TargetURL:    server.URL,
		SideEffectCh: sideEffects,
		Flusher: fakeEngineFlusher{flush: func(ctx context.Context) error {
			// Simulate tcpProxy.flushConn parsing bytes slightly after HTTP response completes.
			time.Sleep(5 * time.Millisecond)
			sideEffects <- model.NewSQLSideEffect("mysql", "SELECT flushed_after_http", time.Now().UnixMilli())
			return nil
		}},
		FlushTimeout: 200 * time.Millisecond,
	})

	results, err := engine.Run()
	if err != nil {
		t.Fatalf("Run() error: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("len(results) = %d, want 1", len(results))
	}
	if len(results[0].Replayed.SideEffects) != 1 {
		t.Fatalf("replayed sideEffects len = %d, want 1", len(results[0].Replayed.SideEffects))
	}
	if got := results[0].Replayed.SideEffects[0].SQL().Query; got != "SELECT flushed_after_http" {
		t.Fatalf("side effect query = %q, want %q", got, "SELECT flushed_after_http")
	}
}

func TestEngineRun_RetryScopesSideEffectsToWinningAttempt(t *testing.T) {
	store, session := newReplayStore(t)
	original := &model.Record{
		ID:        "orig-1",
		SessionID: session.ID,
		Sequence:  1,
		Request: model.HTTPRequest{
			Method: "GET",
			Path:   "/retry",
		},
	}
	if err := store.AppendRecord(session.ID, original); err != nil {
		t.Fatalf("AppendRecord() error: %v", err)
	}

	sideEffects := make(chan model.SideEffect, 4)
	var (
		mu       sync.Mutex
		attempts int
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		attempts++
		attempt := attempts
		mu.Unlock()

		if attempt == 1 {
			sideEffects <- model.NewSQLSideEffect("mysql", "SELECT failed_attempt", time.Now().UnixMilli())
			time.Sleep(5 * time.Millisecond)
			hj, ok := w.(http.Hijacker)
			if ok {
				if conn, _, err := hj.Hijack(); err == nil {
					_ = conn.Close()
					return
				}
			}
			return
		}

		time.Sleep(5 * time.Millisecond)
		sideEffects <- model.NewSQLSideEffect("mysql", "SELECT winning_attempt", time.Now().UnixMilli())
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer server.Close()

	engine := NewEngine(store, EngineConfig{
		SessionID:    session.ID,
		TargetURL:    server.URL,
		RetryCount:   1,
		SideEffectCh: sideEffects,
	})

	results, err := engine.Run()
	if err != nil {
		t.Fatalf("Run() error: %v", err)
	}
	if len(results) != 1 || results[0].Error != nil {
		t.Fatalf("unexpected replay results: %+v", results)
	}
	if len(results[0].Replayed.SideEffects) != 1 {
		t.Fatalf("replayed sideEffects = %+v, want only winning attempt", results[0].Replayed.SideEffects)
	}
	if got := results[0].Replayed.SideEffects[0].SQL().Query; got != "SELECT winning_attempt" {
		t.Fatalf("side effect query = %q, want %q", got, "SELECT winning_attempt")
	}
}

func TestEngineRun_RepeatedReplayReplacesRecordsAndSetsSessionID(t *testing.T) {
	store, session := newReplayStore(t)
	original := &model.Record{
		ID:        "orig-1",
		SessionID: session.ID,
		Sequence:  1,
		Request: model.HTTPRequest{
			Method: "GET",
			Path:   "/hello",
		},
	}
	if err := store.AppendRecord(session.ID, original); err != nil {
		t.Fatalf("AppendRecord() error: %v", err)
	}

	callCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		if callCount == 1 {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("first"))
			return
		}
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte("second"))
	}))
	defer server.Close()

	engine := NewEngine(store, EngineConfig{
		SessionID: session.ID,
		TargetURL: server.URL,
	})
	if _, err := engine.Run(); err != nil {
		t.Fatalf("first Run() error: %v", err)
	}
	if _, err := engine.Run(); err != nil {
		t.Fatalf("second Run() error: %v", err)
	}

	replays, err := store.ListReplayRecords(session.ID)
	if err != nil {
		t.Fatalf("ListReplayRecords() error: %v", err)
	}
	if len(replays) != 1 {
		t.Fatalf("len(replays) = %d, want 1 (repeated replay must replace, not append)", len(replays))
	}
	if replays[0].Response.StatusCode != http.StatusAccepted || string(replays[0].Response.Body) != "second" {
		t.Fatalf("replays[0] = status %d body %q, want 202/second", replays[0].Response.StatusCode, string(replays[0].Response.Body))
	}
	if replays[0].SessionID != session.ID {
		t.Fatalf("replays[0].SessionID = %q, want %q", replays[0].SessionID, session.ID)
	}
}

func TestEngineRunContext_CancellationDoesNotOverwriteExistingReplays(t *testing.T) {
	store, session := newReplayStore(t)
	for seq := 1; seq <= 2; seq++ {
		if err := store.AppendRecord(session.ID, &model.Record{
			ID:        "orig",
			SessionID: session.ID,
			Sequence:  seq,
			Request:   model.HTTPRequest{Method: "GET", Path: "/slow"},
		}); err != nil {
			t.Fatalf("AppendRecord(%d) error: %v", seq, err)
		}
	}
	if err := store.AppendReplayRecord(session.ID, &model.Record{
		ID:        "existing-replay",
		SessionID: session.ID,
		Sequence:  1,
	}); err != nil {
		t.Fatalf("AppendReplayRecord() error: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cancel()
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	engine := NewEngine(store, EngineConfig{
		SessionID: session.ID,
		TargetURL: server.URL,
		Delay:     50 * time.Millisecond,
	})
	if _, err := engine.RunContext(ctx); err == nil {
		t.Fatal("expected cancelled RunContext to return error")
	}

	replays, err := store.ListReplayRecords(session.ID)
	if err != nil {
		t.Fatalf("ListReplayRecords() error: %v", err)
	}
	if len(replays) != 1 || replays[0].ID != "existing-replay" {
		t.Fatalf("existing replays = %+v, want untouched existing-replay", replays)
	}
}
