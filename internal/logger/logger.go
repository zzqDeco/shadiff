package logger

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var (
	instance  atomic.Pointer[slog.Logger]
	logWriter *dailyFileWriter
	mu        sync.Mutex
	nowFunc   = time.Now
)

type dailyFileWriter struct {
	mu          sync.Mutex
	logDir      string
	currentDate string
	file        *os.File
	closed      bool
	now         func() time.Time
}

func newDailyFileWriter(logDir string, now func() time.Time) (*dailyFileWriter, string, error) {
	if now == nil {
		now = time.Now
	}
	w := &dailyFileWriter{
		logDir: logDir,
		now:    now,
	}
	today := w.now().Format("2006-01-02")
	logPath, err := w.openForDateLocked(today)
	if err != nil {
		return nil, "", err
	}
	return w, logPath, nil
}

func (w *dailyFileWriter) openForDateLocked(date string) (string, error) {
	fileName := fmt.Sprintf("shadiff-%s.log", date)
	logPath := filepath.Join(w.logDir, fileName)
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return "", fmt.Errorf("failed to open log file %s: %w", logPath, err)
	}
	if w.file != nil {
		_ = w.file.Sync()
		_ = w.file.Close()
	}
	w.file = f
	w.currentDate = date
	return logPath, nil
}

func (w *dailyFileWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return len(p), nil
	}
	today := w.now().Format("2006-01-02")
	if w.file == nil || today != w.currentDate {
		if _, err := w.openForDateLocked(today); err != nil {
			return 0, err
		}
	}
	return w.file.Write(p)
}

func (w *dailyFileWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.closed = true
	if w.file == nil {
		return nil
	}
	syncErr := w.file.Sync()
	closeErr := w.file.Close()
	w.file = nil
	w.currentDate = ""
	if closeErr != nil {
		return closeErr
	}
	return syncErr
}

// Init initializes the global logger. Logs are written to stderr and a daily-rotated file.
// When daemonMode is true, logs are written only to the file (no stderr output).
func Init(logDir, level string, daemonMode ...bool) error {
	mu.Lock()
	defer mu.Unlock()

	isDaemon := len(daemonMode) > 0 && daemonMode[0]

	if err := os.MkdirAll(logDir, 0755); err != nil {
		return fmt.Errorf("failed to create log directory: %w", err)
	}

	w, logPath, err := newDailyFileWriter(logDir, nowFunc)
	if err != nil {
		return err
	}

	if logWriter != nil {
		_ = logWriter.Close()
	}
	logWriter = w

	var writer io.Writer
	if isDaemon {
		writer = w
	} else {
		writer = io.MultiWriter(os.Stderr, w)
	}

	slogLevel := slog.LevelInfo
	switch strings.ToLower(level) {
	case "debug":
		slogLevel = slog.LevelDebug
	case "warn":
		slogLevel = slog.LevelWarn
	case "error":
		slogLevel = slog.LevelError
	}

	handler := slog.NewTextHandler(writer, &slog.HandlerOptions{
		Level:     slogLevel,
		AddSource: false,
	})

	l := slog.New(handler)
	instance.Store(l)
	slog.SetDefault(l)

	l.Info("Logger initialized",
		"logPath", logPath,
		"pid", os.Getpid(),
		"daemon", isDaemon,
	)

	return nil
}

// Close flushes and closes the log file.
func Close() {
	mu.Lock()
	defer mu.Unlock()
	instance.Store(nil)
	if logWriter != nil {
		_ = logWriter.Close()
		logWriter = nil
	}
}

// L returns the global logger instance.
func L() *slog.Logger {
	if l := instance.Load(); l != nil {
		return l
	}
	return slog.Default()
}

// --- Domain convenience methods ---

// CaptureEvent logs a capture event.
func CaptureEvent(event string, attrs ...any) {
	args := []any{"event", event}
	args = append(args, attrs...)
	L().Info("[CAPTURE]", args...)
}

// ReplayEvent logs a replay event.
func ReplayEvent(event string, attrs ...any) {
	args := []any{"event", event}
	args = append(args, attrs...)
	L().Info("[REPLAY]", args...)
}

// DiffEvent logs a diff event.
func DiffEvent(event string, attrs ...any) {
	args := []any{"event", event}
	args = append(args, attrs...)
	L().Info("[DIFF]", args...)
}

// DBHookEvent logs a database hook event.
func DBHookEvent(event string, dbType string, attrs ...any) {
	args := []any{"event", event, "dbType", dbType}
	args = append(args, attrs...)
	L().Info("[DBHOOK]", args...)
}

// SessionEvent logs a session event.
func SessionEvent(event string, sessionID string, attrs ...any) {
	args := []any{"event", event, "session_id", sessionID}
	args = append(args, attrs...)
	L().Info("[SESSION]", args...)
}

// Error logs a general error. Passing a nil err is safe and logs "<nil>".
func Error(msg string, err error, attrs ...any) {
	errMsg := "<nil>"
	if err != nil {
		errMsg = err.Error()
	}
	args := make([]any, 0, len(attrs)+2)
	args = append(args, "error", errMsg)
	args = append(args, attrs...)
	L().Error(msg, args...)
}

// Debug logs a debug message.
func Debug(msg string, attrs ...any) {
	L().Debug(msg, attrs...)
}

// Info logs an informational message.
func Info(msg string, attrs ...any) {
	L().Info(msg, attrs...)
}

// Warn logs a warning message.
func Warn(msg string, attrs ...any) {
	L().Warn(msg, attrs...)
}
