package capture

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/zzqDeco/shadiff/internal/model"
	"github.com/zzqDeco/shadiff/internal/storage"
)

type fakeFlusher struct {
	flush func(context.Context) error
}

func (f fakeFlusher) Flush(ctx context.Context) error {
	if f.flush == nil {
		return nil
	}
	return f.flush(ctx)
}

func newProxyTestStore(t *testing.T) (*storage.FileStore, *model.Session) {
	t.Helper()

	store, err := storage.NewFileStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewFileStore() error: %v", err)
	}
	session := &model.Session{
		Name:   "proxy-test",
		Status: model.SessionRecording,
		Source: model.EndpointConfig{BaseURL: "http://source"},
	}
	if err := store.Create(session); err != nil {
		t.Fatalf("Create() error: %v", err)
	}
	return store, session
}

func TestProxy_TruncatesBodies(t *testing.T) {
	var upstreamBody string
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		upstreamBody = string(body)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte("resp:" + string(body)))
	}))
	defer target.Close()

	store, session := newProxyTestStore(t)
	recorder := NewRecorder(session.ID, store)
	defer recorder.Stop()

	proxy, err := NewProxy(target.URL, recorder, ProxyOptions{MaxBodySize: 4})
	if err != nil {
		t.Fatalf("NewProxy() error: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "http://proxy.local/api/test", strings.NewReader("123456"))
	resp := httptest.NewRecorder()
	proxy.ServeHTTP(resp, req)

	records, err := store.ListRecords(session.ID)
	if err != nil {
		t.Fatalf("ListRecords() error: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("expected 1 record, got %d", len(records))
	}

	record := records[0]
	if got := string(record.Request.Body); got != "1234" {
		t.Fatalf("request body = %q, want %q", got, "1234")
	}
	if record.Request.BodyLen != 6 {
		t.Fatalf("request bodyLen = %d, want %d", record.Request.BodyLen, 6)
	}
	if record.Request.BodyRef == "" {
		t.Fatal("expected request body artifact ref for truncated request body")
	}
	reader, err := store.OpenRequestBodyArtifact(session.ID, record.Request.BodyRef)
	if err != nil {
		t.Fatalf("OpenRequestBodyArtifact() error: %v", err)
	}
	fullBody, err := io.ReadAll(reader)
	_ = reader.Close()
	if err != nil {
		t.Fatalf("ReadAll() error: %v", err)
	}
	if string(fullBody) != "123456" {
		t.Fatalf("artifact body = %q, want %q", string(fullBody), "123456")
	}
	if upstreamBody != "123456" {
		t.Fatalf("upstream body = %q, want %q", upstreamBody, "123456")
	}
	if got := string(record.Response.Body); got != "resp" {
		t.Fatalf("response body = %q, want %q", got, "resp")
	}
	if record.Response.BodyLen != 11 {
		t.Fatalf("response bodyLen = %d, want %d", record.Response.BodyLen, 11)
	}
}

func TestProxy_LargeRequestBodyIsFullyForwarded(t *testing.T) {
	const requestBody = "abcdefghijklmnopqrstuvwxyz"

	var upstreamBody string
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		upstreamBody = string(body)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer target.Close()

	store, session := newProxyTestStore(t)
	recorder := NewRecorder(session.ID, store)
	defer recorder.Stop()

	proxy, err := NewProxy(target.URL, recorder, ProxyOptions{MaxBodySize: 5})
	if err != nil {
		t.Fatalf("NewProxy() error: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "http://proxy.local/api/upload", strings.NewReader(requestBody))
	resp := httptest.NewRecorder()
	proxy.ServeHTTP(resp, req)

	records, err := store.ListRecords(session.ID)
	if err != nil {
		t.Fatalf("ListRecords() error: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("expected 1 record, got %d", len(records))
	}
	if upstreamBody != requestBody {
		t.Fatalf("upstream body = %q, want %q", upstreamBody, requestBody)
	}
	if got := string(records[0].Request.Body); got != requestBody[:5] {
		t.Fatalf("request body = %q, want %q", got, requestBody[:5])
	}
	if records[0].Request.BodyLen != int64(len(requestBody)) {
		t.Fatalf("request bodyLen = %d, want %d", records[0].Request.BodyLen, len(requestBody))
	}
	if records[0].Request.BodyRef == "" {
		t.Fatal("expected request body artifact ref for large request body")
	}
	reader, err := store.OpenRequestBodyArtifact(session.ID, records[0].Request.BodyRef)
	if err != nil {
		t.Fatalf("OpenRequestBodyArtifact() error: %v", err)
	}
	fullBody, err := io.ReadAll(reader)
	_ = reader.Close()
	if err != nil {
		t.Fatalf("ReadAll() error: %v", err)
	}
	if string(fullBody) != requestBody {
		t.Fatalf("artifact body = %q, want %q", string(fullBody), requestBody)
	}
}

func TestProxy_ExcludePathSkipsRecording(t *testing.T) {
	const requestBody = "skip-me-but-forward-me"

	var upstreamBody string
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		upstreamBody = string(body)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer target.Close()

	store, session := newProxyTestStore(t)
	recorder := NewRecorder(session.ID, store)
	defer recorder.Stop()

	proxy, err := NewProxy(target.URL, recorder, ProxyOptions{ExcludePathPrefixes: []string{"/health"}})
	if err != nil {
		t.Fatalf("NewProxy() error: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "http://proxy.local/healthz", strings.NewReader(requestBody))
	resp := httptest.NewRecorder()
	proxy.ServeHTTP(resp, req)

	records, err := store.ListRecords(session.ID)
	if err != nil {
		t.Fatalf("ListRecords() error: %v", err)
	}
	if len(records) != 0 {
		t.Fatalf("expected 0 records, got %d", len(records))
	}
	if upstreamBody != requestBody {
		t.Fatalf("upstream body = %q, want %q", upstreamBody, requestBody)
	}
}

func TestProxy_CapturesFullRequestBodyEvenIfUpstreamDoesNotReadIt(t *testing.T) {
	const requestBody = "request-body-captured-before-upstream-read"

	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer target.Close()

	store, session := newProxyTestStore(t)
	recorder := NewRecorder(session.ID, store)
	defer recorder.Stop()

	proxy, err := NewProxy(target.URL, recorder, ProxyOptions{MaxBodySize: 7})
	if err != nil {
		t.Fatalf("NewProxy() error: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "http://proxy.local/api/login", strings.NewReader(requestBody))
	resp := httptest.NewRecorder()
	proxy.ServeHTTP(resp, req)

	records, err := store.ListRecords(session.ID)
	if err != nil {
		t.Fatalf("ListRecords() error: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("expected 1 record, got %d", len(records))
	}
	if got := string(records[0].Request.Body); got != requestBody[:7] {
		t.Fatalf("request body = %q, want %q", got, requestBody[:7])
	}
	if records[0].Request.BodyLen != int64(len(requestBody)) {
		t.Fatalf("request bodyLen = %d, want %d", records[0].Request.BodyLen, len(requestBody))
	}
	if records[0].Request.BodyRef == "" {
		t.Fatal("expected request body artifact ref")
	}
	reader, err := store.OpenRequestBodyArtifact(session.ID, records[0].Request.BodyRef)
	if err != nil {
		t.Fatalf("OpenRequestBodyArtifact() error: %v", err)
	}
	fullBody, err := io.ReadAll(reader)
	_ = reader.Close()
	if err != nil {
		t.Fatalf("ReadAll() error: %v", err)
	}
	if string(fullBody) != requestBody {
		t.Fatalf("artifact body = %q, want %q", string(fullBody), requestBody)
	}
}

func TestProxy_ExcludedPathsDoNotInheritUnrelatedSideEffects(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}))
	defer target.Close()

	store, session := newProxyTestStore(t)
	recorder := NewRecorder(session.ID, store)
	defer recorder.Stop()

	proxy, err := NewProxy(target.URL, recorder, ProxyOptions{ExcludePathPrefixes: []string{"/health"}})
	if err != nil {
		t.Fatalf("NewProxy() error: %v", err)
	}

	recorder.SideEffectChan() <- model.NewSQLSideEffect("mysql", "SELECT orphan", 1)

	skippedReq := httptest.NewRequest(http.MethodGet, "http://proxy.local/healthz", nil)
	skippedResp := httptest.NewRecorder()
	proxy.ServeHTTP(skippedResp, skippedReq)

	time.Sleep(5 * time.Millisecond)

	recordedReq := httptest.NewRequest(http.MethodGet, "http://proxy.local/api", nil)
	recordedResp := httptest.NewRecorder()
	proxy.ServeHTTP(recordedResp, recordedReq)

	records, err := store.ListRecords(session.ID)
	if err != nil {
		t.Fatalf("ListRecords() error: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("records len = %d, want 1", len(records))
	}
	if len(records[0].SideEffects) != 0 {
		t.Fatalf("sideEffects len = %d, want 0", len(records[0].SideEffects))
	}
}

func TestProxy_FlushesSideEffectsBeforeClosingScope(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer target.Close()

	store, session := newProxyTestStore(t)
	recorder := NewRecorder(session.ID, store)
	defer recorder.Stop()

	proxy, err := NewProxy(target.URL, recorder, ProxyOptions{
		Flusher: fakeFlusher{flush: func(ctx context.Context) error {
			recorder.SideEffectChan() <- model.NewSQLSideEffect("mysql", "SELECT delayed", time.Now().UnixMilli())
			return nil
		}},
		FlushTimeout: 50 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("NewProxy() error: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "http://proxy.local/api", nil)
	resp := httptest.NewRecorder()
	proxy.ServeHTTP(resp, req)

	records, err := store.ListRecords(session.ID)
	if err != nil {
		t.Fatalf("ListRecords() error: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("records len = %d, want 1", len(records))
	}
	if len(records[0].SideEffects) != 1 {
		t.Fatalf("sideEffects len = %d, want 1", len(records[0].SideEffects))
	}
	if records[0].SideEffects[0].SQL().Query != "SELECT delayed" {
		t.Fatalf("side effect query = %q, want %q", records[0].SideEffects[0].SQL().Query, "SELECT delayed")
	}
}

func TestProxy_FlushTimeoutDoesNotPreventRecording(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer target.Close()

	store, session := newProxyTestStore(t)
	recorder := NewRecorder(session.ID, store)
	defer recorder.Stop()

	proxy, err := NewProxy(target.URL, recorder, ProxyOptions{
		Flusher: fakeFlusher{flush: func(ctx context.Context) error {
			<-ctx.Done()
			return ctx.Err()
		}},
		FlushTimeout: time.Millisecond,
	})
	if err != nil {
		t.Fatalf("NewProxy() error: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "http://proxy.local/api", nil)
	resp := httptest.NewRecorder()
	proxy.ServeHTTP(resp, req)

	records, err := store.ListRecords(session.ID)
	if err != nil {
		t.Fatalf("ListRecords() error: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("records len = %d, want 1", len(records))
	}
}

func TestProxy_PreservesTargetBasePathPrefix(t *testing.T) {
	var upstreamPath string
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamPath = r.URL.Path
		w.WriteHeader(http.StatusOK)
	}))
	defer target.Close()

	store, session := newProxyTestStore(t)
	recorder := NewRecorder(session.ID, store)
	defer recorder.Stop()

	proxy, err := NewProxy(target.URL+"/api/v1/", recorder, ProxyOptions{})
	if err != nil {
		t.Fatalf("NewProxy() error: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "http://proxy.local/users/42", nil)
	resp := httptest.NewRecorder()
	proxy.ServeHTTP(resp, req)

	if upstreamPath != "/api/v1/users/42" {
		t.Fatalf("upstream path = %q, want %q", upstreamPath, "/api/v1/users/42")
	}

	records, err := store.ListRecords(session.ID)
	if err != nil {
		t.Fatalf("ListRecords() error: %v", err)
	}
	if len(records) != 1 || records[0].Request.Path != "/users/42" {
		t.Fatalf("recorded path = %+v, want /users/42", records)
	}
}

func TestProxy_StreamsSSEViaFlusherAndCapturesBody(t *testing.T) {
	chunk1Received := make(chan struct{})
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, ok := w.(http.Flusher)
		if !ok {
			t.Error("upstream writer does not implement http.Flusher")
			return
		}
		_, _ = w.Write([]byte("data: first\n\n"))
		flusher.Flush()

		select {
		case <-chunk1Received:
		case <-time.After(2 * time.Second):
			t.Error("timed out waiting for client to receive flushed SSE chunk")
			return
		}
		_, _ = w.Write([]byte("data: second\n\n"))
		flusher.Flush()
	}))
	defer target.Close()

	store, session := newProxyTestStore(t)
	recorder := NewRecorder(session.ID, store)
	defer recorder.Stop()

	proxy, err := NewProxy(target.URL, recorder, ProxyOptions{MaxBodySize: 1024})
	if err != nil {
		t.Fatalf("NewProxy() error: %v", err)
	}
	proxyServer := httptest.NewServer(proxy)
	defer proxyServer.Close()

	resp, err := http.Get(proxyServer.URL + "/events")
	if err != nil {
		t.Fatalf("http.Get() error: %v", err)
	}
	defer resp.Body.Close()

	reader := bufio.NewReader(resp.Body)
	firstLine, err := reader.ReadString('\n')
	if err != nil {
		t.Fatalf("ReadString(first) error: %v", err)
	}
	if firstLine != "data: first\n" {
		t.Fatalf("firstLine = %q, want %q", firstLine, "data: first\n")
	}
	close(chunk1Received)

	rest, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("ReadAll(rest) error: %v", err)
	}
	if !strings.Contains(string(rest), "data: second") {
		t.Fatalf("rest = %q, want data: second", string(rest))
	}

	deadline := time.Now().Add(time.Second)
	for {
		records, err := store.ListRecords(session.ID)
		if err != nil {
			t.Fatalf("ListRecords() error: %v", err)
		}
		if len(records) == 1 {
			wantBody := "data: first\n\ndata: second\n\n"
			if string(records[0].Response.Body) != wantBody {
				t.Fatalf("recorded body = %q, want %q", string(records[0].Response.Body), wantBody)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for streamed record; got %d", len(records))
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestResponseRecorder_ImplicitWriteLocksStatusAndSupportsUnwrap(t *testing.T) {
	base := httptest.NewRecorder()
	rr := &responseRecorder{
		ResponseWriter: base,
		statusCode:     http.StatusOK,
		maxBodySize:    64,
	}

	if _, err := rr.Write([]byte("hello")); err != nil {
		t.Fatalf("Write() error: %v", err)
	}
	rr.WriteHeader(http.StatusInternalServerError)
	if rr.statusCode != http.StatusOK {
		t.Fatalf("statusCode = %d, want %d after implicit Write", rr.statusCode, http.StatusOK)
	}
	if rr.Unwrap() != base {
		t.Fatal("Unwrap() did not return underlying ResponseWriter")
	}
	if _, _, err := rr.Hijack(); err == nil {
		t.Fatal("expected Hijack() error when underlying writer does not implement http.Hijacker")
	}
}
