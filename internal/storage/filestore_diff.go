package storage

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/zzqDeco/shadiff/internal/model"
)

// SaveResults saves diff results.
func (fs *FileStore) SaveResults(sessionID string, results []model.DiffResult) error {
	fs.mu.Lock()
	defer fs.mu.Unlock()

	dir, err := fs.sessionDir(sessionID)
	if err != nil {
		return err
	}

	path := filepath.Join(dir, "diff-results.json")
	data, err := json.MarshalIndent(results, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal diff results: %w", err)
	}
	return writeFileAtomic(dir, path, "diff-results-*.json.tmp", data, 0644)
}

// LoadResults loads diff results.
func (fs *FileStore) LoadResults(sessionID string) ([]model.DiffResult, error) {
	fs.mu.RLock()
	defer fs.mu.RUnlock()

	dir, err := fs.sessionDir(sessionID)
	if err != nil {
		return nil, err
	}

	path := filepath.Join(dir, "diff-results.json")
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	var results []model.DiffResult
	if err := json.Unmarshal(data, &results); err != nil {
		return nil, fmt.Errorf("unmarshal diff results: %w", err)
	}
	return results, nil
}
