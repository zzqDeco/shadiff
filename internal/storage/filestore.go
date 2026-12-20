package storage

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// FileStore is a file-system-based storage implementation.
// Directory structure: {baseDir}/sessions/{id}/session.json, records.jsonl, replay-records.jsonl, diff-results.json.
type FileStore struct {
	baseDir string
	mu      sync.RWMutex
}

// NewFileStore creates a new file store instance.
func NewFileStore(baseDir string) (*FileStore, error) {
	dir := filepath.Join(baseDir, "sessions")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("create sessions dir: %w", err)
	}
	return &FileStore{baseDir: dir}, nil
}

func writeFileAtomic(dir, targetPath, pattern string, data []byte, perm os.FileMode) error {
	tmpFile, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return fmt.Errorf("create temp %s: %w", filepath.Base(targetPath), err)
	}
	tmpName := tmpFile.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmpFile.Write(data); err != nil {
		_ = tmpFile.Close()
		return fmt.Errorf("write temp %s: %w", filepath.Base(targetPath), err)
	}
	if err := tmpFile.Close(); err != nil {
		return fmt.Errorf("close temp %s: %w", filepath.Base(targetPath), err)
	}
	if err := os.Chmod(tmpName, perm); err != nil {
		return fmt.Errorf("chmod temp %s: %w", filepath.Base(targetPath), err)
	}
	if err := os.Rename(tmpName, targetPath); err != nil {
		return fmt.Errorf("replace %s: %w", filepath.Base(targetPath), err)
	}
	cleanup = false
	return nil
}
