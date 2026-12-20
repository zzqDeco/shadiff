package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

// Store is a thread-safe configuration store, persisted to ~/.shadiff/config.json
type Store struct {
	path   string
	config *AppConfig
	mu     sync.RWMutex
}

// NewStore creates a config store instance, automatically loading or initializing default config.
func NewStore() (*Store, error) {
	return NewStoreWithPath("")
}

// DefaultPath returns the default config file path.
func DefaultPath() (string, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(homeDir, ".shadiff")
	return filepath.Join(dir, "config.json"), nil
}

// NewStoreWithPath creates a config store for the provided path.
// If path is empty, ~/.shadiff/config.json is used.
// Missing config files are initialized from defaults and written to disk.
func NewStoreWithPath(path string) (*Store, error) {
	if path == "" {
		var err error
		path, err = DefaultPath()
		if err != nil {
			return nil, err
		}
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, err
	}
	s := &Store{
		path:   path,
		config: DefaultConfig(),
	}
	if err := s.Load(); err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		if err := s.Save(); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// Load reads config from file.
func (s *Store) Load() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := os.ReadFile(s.path)
	if err != nil {
		return err
	}
	cfg := DefaultConfig()
	if err := json.Unmarshal(data, cfg); err != nil {
		return err
	}
	s.config = cfg
	return nil
}

// Save writes config to file atomically.
func (s *Store) Save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := json.MarshalIndent(s.config, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(s.path, data, 0644)
}

// Get returns a deep copy of the config.
func (s *Store) Get() *AppConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneAppConfig(s.config)
}

// Update atomically updates the config and persists it.
// If writing to disk fails, the in-memory config remains unchanged.
func (s *Store) Update(fn func(*AppConfig)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := cloneAppConfig(s.config)
	fn(next)
	data, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	if err := writeFileAtomic(s.path, data, 0644); err != nil {
		return err
	}
	s.config = next
	return nil
}

func cloneAppConfig(src *AppConfig) *AppConfig {
	if src == nil {
		return nil
	}
	cp := *src
	if src.Capture.ExcludePaths != nil {
		cp.Capture.ExcludePaths = append([]string(nil), src.Capture.ExcludePaths...)
	}
	if src.Capture.DBProxies != nil {
		cp.Capture.DBProxies = append([]DBProxyConfig(nil), src.Capture.DBProxies...)
	}
	if src.Replay.DBProxies != nil {
		cp.Replay.DBProxies = append([]DBProxyConfig(nil), src.Replay.DBProxies...)
	}
	if src.Diff.IgnoreHeaders != nil {
		cp.Diff.IgnoreHeaders = append([]string(nil), src.Diff.IgnoreHeaders...)
	}
	if src.Diff.Rules != nil {
		cp.Diff.Rules = make([]Rule, len(src.Diff.Rules))
		for i, r := range src.Diff.Rules {
			cpRule := r
			if r.Paths != nil {
				cpRule.Paths = append([]string(nil), r.Paths...)
			}
			if r.Tolerance != nil {
				tol := *r.Tolerance
				cpRule.Tolerance = &tol
			}
			cp.Diff.Rules[i] = cpRule
		}
	}
	return &cp
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	tmpFile, err := os.CreateTemp(dir, ".config-*.tmp")
	if err != nil {
		return err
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
		return err
	}
	if err := tmpFile.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, perm); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// DataDir returns the data directory path, preferring the configured DataDir, otherwise defaults to ~/.shadiff
func (s *Store) DataDir() string {
	cfg := s.Get()
	if cfg.Storage.DataDir != "" {
		return cfg.Storage.DataDir
	}
	homeDir, _ := os.UserHomeDir()
	return filepath.Join(homeDir, ".shadiff")
}
