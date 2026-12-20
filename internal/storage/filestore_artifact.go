package storage

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// SaveRequestBodyArtifact persists the full captured request body for a record and returns
// a session-relative artifact path suitable for model.HTTPRequest.BodyRef.
func (fs *FileStore) SaveRequestBodyArtifact(sessionID, recordID string, src io.Reader) (string, error) {
	fs.mu.RLock()
	sessionRoot, err := fs.sessionDir(sessionID)
	fs.mu.RUnlock()
	if err != nil {
		return "", err
	}
	if err := validatePathSegment(recordID, "record ID"); err != nil {
		return "", err
	}

	relPath := filepath.Join("artifacts", "request-bodies", recordID+".bin")
	fullPath := filepath.Join(sessionRoot, relPath)
	artifactDir := filepath.Dir(fullPath)
	if err := os.MkdirAll(artifactDir, 0o755); err != nil {
		return "", fmt.Errorf("create request body artifact dir: %w", err)
	}

	tmpFile, err := os.CreateTemp(artifactDir, ".artifact-*.tmp")
	if err != nil {
		return "", fmt.Errorf("create request body artifact: %w", err)
	}
	tmpName := tmpFile.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := io.Copy(tmpFile, src); err != nil {
		_ = tmpFile.Close()
		return "", fmt.Errorf("write request body artifact: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		return "", fmt.Errorf("close request body artifact: %w", err)
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return "", fmt.Errorf("chmod request body artifact: %w", err)
	}
	if err := os.Rename(tmpName, fullPath); err != nil {
		return "", fmt.Errorf("commit request body artifact: %w", err)
	}
	cleanup = false

	return filepath.ToSlash(relPath), nil
}

// OpenRequestBodyArtifact opens a previously stored request body artifact using its session-relative path.
func (fs *FileStore) OpenRequestBodyArtifact(sessionID, ref string) (io.ReadCloser, error) {
	fs.mu.RLock()
	defer fs.mu.RUnlock()

	fullPath, err := fs.requestBodyArtifactPath(sessionID, ref)
	if err != nil {
		return nil, err
	}

	f, err := os.Open(fullPath)
	if err != nil {
		return nil, fmt.Errorf("open request body artifact: %w", err)
	}
	return f, nil
}
