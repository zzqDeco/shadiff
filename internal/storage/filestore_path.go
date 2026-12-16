package storage

import (
	"fmt"
	"path/filepath"
	"strings"
)

func validatePathSegment(segment, label string) error {
	if segment == "" {
		return fmt.Errorf("%s is empty", label)
	}
	if segment == "." || segment == ".." {
		return fmt.Errorf("invalid %s: %q", label, segment)
	}
	if strings.ContainsRune(segment, 0) || strings.ContainsAny(segment, `/\`) {
		return fmt.Errorf("invalid %s: %q", label, segment)
	}
	if filepath.VolumeName(segment) != "" || filepath.Base(segment) != segment {
		return fmt.Errorf("invalid %s: %q", label, segment)
	}
	return nil
}

func (fs *FileStore) sessionDir(sessionID string) (string, error) {
	if err := validatePathSegment(sessionID, "session ID"); err != nil {
		return "", err
	}

	dir := filepath.Join(fs.baseDir, sessionID)
	rel, err := filepath.Rel(fs.baseDir, dir)
	if err != nil {
		return "", fmt.Errorf("resolve session path: %w", err)
	}
	if rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("invalid session ID: %q", sessionID)
	}
	return dir, nil
}

func (fs *FileStore) requestBodyArtifactPath(sessionID, ref string) (string, error) {
	sessionRoot, err := fs.sessionDir(sessionID)
	if err != nil {
		return "", err
	}
	if ref == "" {
		return "", fmt.Errorf("request body artifact path is empty")
	}
	if strings.ContainsRune(ref, 0) {
		return "", fmt.Errorf("invalid request body artifact path: %s", ref)
	}

	clean := filepath.Clean(filepath.FromSlash(ref))
	if filepath.IsAbs(clean) || filepath.VolumeName(clean) != "" || clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("invalid request body artifact path: %s", ref)
	}

	fullPath := filepath.Join(sessionRoot, clean)
	rel, err := filepath.Rel(sessionRoot, fullPath)
	if err != nil {
		return "", fmt.Errorf("resolve request body artifact path: %w", err)
	}
	if rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("invalid request body artifact path: %s", ref)
	}

	return fullPath, nil
}
