package storage

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/zzqDeco/shadiff/internal/logger"
	"github.com/zzqDeco/shadiff/internal/model"
)

// AppendRecord appends a record to the JSONL file.
func (fs *FileStore) AppendRecord(sessionID string, record *model.Record) error {
	return fs.appendRecord(sessionID, "records.jsonl", record)
}

// AppendReplayRecord appends a replay record to the JSONL file.
func (fs *FileStore) AppendReplayRecord(sessionID string, record *model.Record) error {
	return fs.appendRecord(sessionID, "replay-records.jsonl", record)
}

// ReplaceReplayRecords atomically replaces replay-records.jsonl for a session.
func (fs *FileStore) ReplaceReplayRecords(sessionID string, records []model.Record) error {
	fs.mu.Lock()
	defer fs.mu.Unlock()

	dir, err := fs.sessionDir(sessionID)
	if err != nil {
		return err
	}

	tmpFile, err := os.CreateTemp(dir, "replay-records-*.jsonl.tmp")
	if err != nil {
		return fmt.Errorf("create temp replay-records.jsonl: %w", err)
	}
	tmpName := tmpFile.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	writer := bufio.NewWriter(tmpFile)
	for i := range records {
		data, err := json.Marshal(&records[i])
		if err != nil {
			_ = tmpFile.Close()
			return fmt.Errorf("marshal replay record: %w", err)
		}
		data = append(data, '\n')
		if _, err := writer.Write(data); err != nil {
			_ = tmpFile.Close()
			return fmt.Errorf("write replay record: %w", err)
		}
	}
	if err := writer.Flush(); err != nil {
		_ = tmpFile.Close()
		return fmt.Errorf("flush replay-records.jsonl: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		return fmt.Errorf("close temp replay-records.jsonl: %w", err)
	}
	if err := os.Chmod(tmpName, 0644); err != nil {
		return fmt.Errorf("chmod temp replay-records.jsonl: %w", err)
	}

	targetPath := filepath.Join(dir, "replay-records.jsonl")
	if err := os.Rename(tmpName, targetPath); err != nil {
		return fmt.Errorf("replace replay-records.jsonl: %w", err)
	}
	cleanup = false
	return nil
}

func (fs *FileStore) appendRecord(sessionID, filename string, record *model.Record) error {
	fs.mu.Lock()
	defer fs.mu.Unlock()

	dir, err := fs.sessionDir(sessionID)
	if err != nil {
		return err
	}

	path := filepath.Join(dir, filename)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("open %s: %w", filename, err)
	}
	defer f.Close()

	data, err := json.Marshal(record)
	if err != nil {
		return fmt.Errorf("marshal record: %w", err)
	}
	data = append(data, '\n')
	_, err = f.Write(data)
	return err
}

// ListRecords reads all recorded records for a session.
func (fs *FileStore) ListRecords(sessionID string) ([]model.Record, error) {
	return fs.listRecords(sessionID, "records.jsonl")
}

// ListReplayRecords reads all replay records for a session.
func (fs *FileStore) ListReplayRecords(sessionID string) ([]model.Record, error) {
	return fs.listRecords(sessionID, "replay-records.jsonl")
}

func (fs *FileStore) listRecords(sessionID, filename string) ([]model.Record, error) {
	fs.mu.RLock()
	defer fs.mu.RUnlock()

	dir, err := fs.sessionDir(sessionID)
	if err != nil {
		return nil, err
	}

	path := filepath.Join(dir, filename)
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()

	var records []model.Record
	reader := bufio.NewReaderSize(f, 64*1024)
	lineNum := 0
	for {
		line, err := reader.ReadBytes('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, err
		}
		lineNum++

		trimmed := bytes.TrimSpace(line)
		if len(trimmed) > 0 {
			var rec model.Record
			if unmarshalErr := json.Unmarshal(trimmed, &rec); unmarshalErr != nil {
				logger.Warn("skipping corrupted record line",
					"session", sessionID,
					"file", filename,
					"line", lineNum,
					"error", unmarshalErr.Error(),
				)
			} else {
				records = append(records, rec)
			}
		}

		if errors.Is(err, io.EOF) {
			break
		}
	}
	return records, nil
}

// GetRecord retrieves a single record.
func (fs *FileStore) GetRecord(sessionID string, recordID string) (*model.Record, error) {
	records, err := fs.ListRecords(sessionID)
	if err != nil {
		return nil, err
	}
	for i := range records {
		if records[i].ID == recordID {
			return &records[i], nil
		}
	}
	return nil, fmt.Errorf("record %s not found", recordID)
}

// CountRecords returns the number of valid records in a session by streaming records.jsonl.
func (fs *FileStore) CountRecords(sessionID string) (int, error) {
	fs.mu.RLock()
	defer fs.mu.RUnlock()

	dir, err := fs.sessionDir(sessionID)
	if err != nil {
		return 0, err
	}

	path := filepath.Join(dir, "records.jsonl")
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	defer f.Close()

	count := 0
	reader := bufio.NewReaderSize(f, 64*1024)
	for {
		line, err := reader.ReadBytes('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return 0, err
		}

		trimmed := bytes.TrimSpace(line)
		if len(trimmed) > 0 && trimmed[0] == '{' && json.Valid(trimmed) {
			count++
		}

		if errors.Is(err, io.EOF) {
			break
		}
	}
	return count, nil
}
