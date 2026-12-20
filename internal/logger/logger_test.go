package logger

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func readLatestLog(t *testing.T, dir string) string {
	t.Helper()

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir() error: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected 1 log file, got %d", len(entries))
	}
	data, err := os.ReadFile(filepath.Join(dir, entries[0].Name()))
	if err != nil {
		t.Fatalf("ReadFile() error: %v", err)
	}
	return string(data)
}

func TestInit_RespectsLogLevel(t *testing.T) {
	dir := t.TempDir()
	if err := Init(dir, "warn"); err != nil {
		t.Fatalf("Init() error: %v", err)
	}
	defer Close()

	Debug("debug-msg")
	Info("info-msg")
	Warn("warn-msg")
	Close()

	content := readLatestLog(t, dir)
	if strings.Contains(content, "debug-msg") {
		t.Fatal("expected debug message to be filtered out")
	}
	if strings.Contains(content, "info-msg") {
		t.Fatal("expected info message to be filtered out")
	}
	if !strings.Contains(content, "warn-msg") {
		t.Fatal("expected warn message to be written")
	}
}

func TestInit_DaemonModeWritesToFile(t *testing.T) {
	dir := t.TempDir()
	if err := Init(dir, "info", true); err != nil {
		t.Fatalf("Init() error: %v", err)
	}
	defer Close()

	Info("daemon-msg")
	Close()

	content := readLatestLog(t, dir)
	if !strings.Contains(content, "daemon-msg") {
		t.Fatal("expected daemon log to be written to file")
	}
}

func TestL_ReturnsDefaultWhenUninitialized(t *testing.T) {
	Close()
	if L() == nil {
		t.Fatal("expected default logger when instance is nil")
	}
}

func TestConvenienceLoggingHelpersWriteEntries(t *testing.T) {
	dir := t.TempDir()
	if err := Init(dir, "info"); err != nil {
		t.Fatalf("Init() error: %v", err)
	}
	defer Close()

	CaptureEvent("captured", "path", "/ok")
	ReplayEvent("replayed", "path", "/ok")
	DiffEvent("diffed", "path", "/ok")
	DBHookEvent("started", "mysql", "listen", ":13306")
	SessionEvent("updated", "sess-1")
	Error("oops", errTest)
	Close()

	content := readLatestLog(t, dir)
	for _, want := range []string{"[CAPTURE]", "[REPLAY]", "[DIFF]", "[DBHOOK]", "[SESSION]", "oops"} {
		if !strings.Contains(content, want) {
			t.Fatalf("expected log to contain %q\ncontent=%s", want, content)
		}
	}
}

func TestError_NilErrorDoesNotPanic(t *testing.T) {
	dir := t.TempDir()
	if err := Init(dir, "info", true); err != nil {
		t.Fatalf("Init() error: %v", err)
	}
	defer Close()

	Error("nil-err-case", nil, "key", "val")
	Close()

	content := readLatestLog(t, dir)
	if !strings.Contains(content, "nil-err-case") || !strings.Contains(content, "<nil>") {
		t.Fatalf("expected nil error log entry, got:\n%s", content)
	}
}

func TestInit_RotatesAcrossMidnight(t *testing.T) {
	dir := t.TempDir()

	var clockMu sync.Mutex
	current := time.Date(2026, 6, 30, 23, 59, 59, 0, time.UTC)

	oldNow := nowFunc
	nowFunc = func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return current
	}
	t.Cleanup(func() {
		Close()
		nowFunc = oldNow
	})

	if err := Init(dir, "info", true); err != nil {
		t.Fatalf("Init() error: %v", err)
	}

	Info("day-one-entry")

	clockMu.Lock()
	current = time.Date(2026, 7, 1, 0, 0, 1, 0, time.UTC)
	clockMu.Unlock()

	Info("day-two-entry")
	Close()

	day1Path := filepath.Join(dir, "shadiff-2026-06-30.log")
	day2Path := filepath.Join(dir, "shadiff-2026-07-01.log")

	day1Data, err := os.ReadFile(day1Path)
	if err != nil {
		t.Fatalf("ReadFile(%s) error: %v", day1Path, err)
	}
	day2Data, err := os.ReadFile(day2Path)
	if err != nil {
		t.Fatalf("ReadFile(%s) error: %v", day2Path, err)
	}

	if !strings.Contains(string(day1Data), "day-one-entry") {
		t.Fatalf("expected day 1 log to contain day-one-entry, got:\n%s", string(day1Data))
	}
	if strings.Contains(string(day1Data), "day-two-entry") {
		t.Fatalf("did not expect day-two-entry in day 1 log:\n%s", string(day1Data))
	}
	if !strings.Contains(string(day2Data), "day-two-entry") {
		t.Fatalf("expected day 2 log to contain day-two-entry, got:\n%s", string(day2Data))
	}
}

func TestLogger_ConcurrentInitLogClose(t *testing.T) {
	dir := t.TempDir()
	defer Close()

	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				Info("concurrent-log", "worker", id, "iter", j)
			}
		}(i)
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for j := 0; j < 5; j++ {
			_ = Init(dir, "info", true)
			Close()
		}
	}()
	wg.Wait()
}
