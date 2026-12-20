package replay

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/zzqDeco/shadiff/internal/logger"
	"github.com/zzqDeco/shadiff/internal/model"
	"github.com/zzqDeco/shadiff/internal/storage"

	"github.com/google/uuid"
)

// WorkerPool is a concurrent replay worker pool
type WorkerPool struct {
	concurrency int
	retryCount  int
	maxBodySize int64
	client      *http.Client
	transform   TransformConfig
	store       *storage.FileStore
}

// NewWorkerPool creates a new worker pool
func NewWorkerPool(store *storage.FileStore, concurrency int, timeout time.Duration, retryCount int, transform TransformConfig) *WorkerPool {
	return &WorkerPool{
		concurrency: concurrency,
		retryCount:  retryCount,
		client: &http.Client{
			Timeout: timeout,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		transform: transform,
		store:     store,
	}
}

// SetMaxBodySize configures the maximum inline response body preview captured per replay request.
// A non-positive value disables truncation.
func (wp *WorkerPool) SetMaxBodySize(maxBodySize int64) {
	wp.maxBodySize = maxBodySize
}

// ReplayResult holds the result of a single replay
type ReplayResult struct {
	Original   model.Record // original recorded record
	Replayed   model.Record // record obtained from replay
	Error      error        // replay error
	StartedAt  int64
	FinishedAt int64
}

// Execute replays a batch of records concurrently
func (wp *WorkerPool) Execute(records []model.Record, delay time.Duration) []ReplayResult {
	return wp.ExecuteContext(context.Background(), records, delay)
}

// ExecuteContext replays a batch of records concurrently until completion or ctx cancellation.
func (wp *WorkerPool) ExecuteContext(ctx context.Context, records []model.Record, delay time.Duration) []ReplayResult {
	if ctx == nil {
		ctx = context.Background()
	}
	results := make([]ReplayResult, len(records))

	if wp.concurrency <= 1 {
		// Sequential replay
		for i, rec := range records {
			if ctx.Err() != nil {
				break
			}
			results[i] = wp.replayOneContext(ctx, rec)
			if delay > 0 && i < len(records)-1 {
				if !sleepWithContext(ctx, delay) {
					break
				}
			}
		}
		return results
	}

	// Concurrent replay
	jobs := make(chan int, len(records))
	var wg sync.WaitGroup

	for w := 0; w < wp.concurrency; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				if ctx.Err() != nil {
					return
				}
				results[idx] = wp.replayOneContext(ctx, records[idx])
				if delay > 0 {
					if !sleepWithContext(ctx, delay) {
						return
					}
				}
			}
		}()
	}

	for i := range records {
		select {
		case jobs <- i:
		case <-ctx.Done():
			close(jobs)
			wg.Wait()
			return results
		}
	}
	close(jobs)
	wg.Wait()

	return results
}

func sleepWithContext(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-ctx.Done():
		return false
	}
}

// replayOne replays a single record
func (wp *WorkerPool) replayOne(original model.Record) ReplayResult {
	return wp.replayOneContext(context.Background(), original)
}

// replayOneContext replays a single record bound to ctx.
func (wp *WorkerPool) replayOneContext(ctx context.Context, original model.Record) ReplayResult {
	if ctx == nil {
		ctx = context.Background()
	}
	result := ReplayResult{Original: original}

	startTime := time.Now()
	result.StartedAt = startTime.UnixMilli()
	httpReq, err := wp.buildReplayRequest(original)
	if httpReq == nil {
		if err == nil {
			err = fmt.Errorf("failed to build request for record %s", original.ID)
		}
		result.Error = err
		result.FinishedAt = time.Now().UnixMilli()
		result.Replayed = model.Record{
			ID:          uuid.New().String()[:8],
			SessionID:   original.SessionID,
			Sequence:    original.Sequence,
			Request:     original.Request,
			SideEffects: []model.SideEffect{},
			RecordedAt:  result.FinishedAt,
			Error:       err.Error(),
		}
		return result
	}

	resp, err := wp.client.Do(httpReq.WithContext(ctx))
	if err != nil && httpReq.Body != nil {
		_ = httpReq.Body.Close()
	}
	for attempt := 0; err != nil && attempt < wp.retryCount && ctx.Err() == nil; attempt++ {
		httpReq, buildErr := wp.buildReplayRequest(original)
		if buildErr != nil {
			err = buildErr
			break
		}
		result.StartedAt = time.Now().UnixMilli()
		resp, err = wp.client.Do(httpReq.WithContext(ctx))
		if err != nil && httpReq.Body != nil {
			_ = httpReq.Body.Close()
		}
	}
	duration := time.Since(startTime).Milliseconds()
	result.FinishedAt = time.Now().UnixMilli()

	if err != nil {
		result.Error = fmt.Errorf("request failed: %w", err)
		result.Replayed = model.Record{
			ID:          uuid.New().String()[:8],
			SessionID:   original.SessionID,
			Sequence:    original.Sequence,
			Request:     original.Request,
			SideEffects: []model.SideEffect{},
			Duration:    duration,
			RecordedAt:  result.FinishedAt,
			Error:       err.Error(),
		}
		return result
	}
	defer resp.Body.Close()

	// Read response body (bounded inline preview while preserving full body length)
	respBody, respBodyLen, err := readResponseBody(resp.Body, wp.maxBodySize)
	if err != nil {
		result.Error = fmt.Errorf("read response body: %w", err)
		result.FinishedAt = time.Now().UnixMilli()
		result.Replayed = model.Record{
			ID:        uuid.New().String()[:8],
			SessionID: original.SessionID,
			Sequence:  original.Sequence,
			Request:   original.Request,
			Response: model.HTTPResponse{
				StatusCode: resp.StatusCode,
				Headers:    cloneHTTPHeaders(resp.Header),
			},
			SideEffects: []model.SideEffect{},
			Duration:    duration,
			RecordedAt:  result.FinishedAt,
			Error:       result.Error.Error(),
		}
		return result
	}
	result.FinishedAt = time.Now().UnixMilli()

	result.Replayed = model.Record{
		ID:        uuid.New().String()[:8],
		SessionID: original.SessionID,
		Sequence:  original.Sequence,
		Request:   original.Request,
		Response: model.HTTPResponse{
			StatusCode: resp.StatusCode,
			Headers:    cloneHTTPHeaders(resp.Header),
			Body:       respBody,
			BodyLen:    respBodyLen,
		},
		SideEffects: []model.SideEffect{},
		Duration:    duration,
		RecordedAt:  result.FinishedAt,
	}

	logger.ReplayEvent("request_replayed",
		"sequence", original.Sequence,
		"method", original.Request.Method,
		"path", original.Request.Path,
		"status", resp.StatusCode,
		"duration_ms", duration,
	)

	return result
}

func (wp *WorkerPool) buildReplayRequest(original model.Record) (*http.Request, error) {
	if original.Request.BodyRef != "" {
		if wp.store == nil {
			return nil, fmt.Errorf("request body artifact requires replay storage")
		}

		body, err := wp.store.OpenRequestBodyArtifact(original.SessionID, original.Request.BodyRef)
		if err != nil {
			return nil, fmt.Errorf("open request body artifact: %w", err)
		}

		httpReq := TransformWithBody(original.Request, wp.transform, body, original.Request.BodyLen)
		if httpReq == nil {
			_ = body.Close()
			return nil, fmt.Errorf("failed to build request for record %s", original.ID)
		}
		return httpReq, nil
	}

	var body io.ReadCloser = http.NoBody
	contentLength := int64(0)
	if len(original.Request.Body) > 0 {
		body = io.NopCloser(bytes.NewReader(original.Request.Body))
		contentLength = int64(len(original.Request.Body))
	}

	httpReq := TransformWithBody(original.Request, wp.transform, body, contentLength)
	if httpReq == nil {
		if body != http.NoBody {
			_ = body.Close()
		}
		return nil, fmt.Errorf("failed to build request for record %s", original.ID)
	}
	return httpReq, nil
}

func readResponseBody(body io.Reader, maxBodySize int64) ([]byte, int64, error) {
	if maxBodySize <= 0 {
		data, err := io.ReadAll(body)
		if err != nil {
			return nil, 0, err
		}
		return data, int64(len(data)), nil
	}

	var (
		preview  bytes.Buffer
		totalLen int64
	)
	buf := make([]byte, 32*1024)
	for {
		n, err := body.Read(buf)
		if n > 0 {
			totalLen += int64(n)
			remaining := maxBodySize - int64(preview.Len())
			if remaining > 0 {
				toWrite := int64(n)
				if toWrite > remaining {
					toWrite = remaining
				}
				_, _ = preview.Write(buf[:toWrite])
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, totalLen, err
		}
	}
	return preview.Bytes(), totalLen, nil
}

func cloneHTTPHeaders(h http.Header) map[string][]string {
	if h == nil {
		return nil
	}
	result := make(map[string][]string, len(h))
	for k, v := range h {
		cp := make([]string, len(v))
		copy(cp, v)
		result[k] = cp
	}
	return result
}
