package replay

import (
	"context"
	"fmt"
	"time"

	"github.com/zzqDeco/shadiff/internal/logger"
	"github.com/zzqDeco/shadiff/internal/model"
	"github.com/zzqDeco/shadiff/internal/storage"
)

// Engine is the replay engine that coordinates reading and replaying recorded data
type Engine struct {
	store              *storage.FileStore
	sessionID          string
	pool               *WorkerPool
	delay              time.Duration
	sideEffectCh       <-chan model.SideEffect
	pendingSideEffects []model.SideEffect
	flusher            sideEffectFlusher
	flushTimeout       time.Duration
}

type sideEffectFlusher interface {
	Flush(context.Context) error
}

// EngineConfig holds the replay engine configuration
type EngineConfig struct {
	SessionID    string
	TargetURL    string
	Concurrency  int
	Timeout      time.Duration
	RetryCount   int
	Delay        time.Duration
	MaxBodySize  int64
	SideEffectCh <-chan model.SideEffect
	Flusher      sideEffectFlusher
	FlushTimeout time.Duration
}

// NewEngine creates a new replay engine
func NewEngine(store *storage.FileStore, cfg EngineConfig) *Engine {
	transform := TransformConfig{
		TargetBaseURL: cfg.TargetURL,
	}

	timeout := cfg.Timeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}

	concurrency := cfg.Concurrency
	if concurrency <= 0 {
		concurrency = 1
	}

	pool := NewWorkerPool(store, concurrency, timeout, cfg.RetryCount, transform)
	pool.SetMaxBodySize(cfg.MaxBodySize)

	return &Engine{
		store:        store,
		sessionID:    cfg.SessionID,
		pool:         pool,
		delay:        cfg.Delay,
		sideEffectCh: cfg.SideEffectCh,
		flusher:      cfg.Flusher,
		flushTimeout: cfg.FlushTimeout,
	}
}

// Run executes the replay and returns all replay results
func (e *Engine) Run() ([]ReplayResult, error) {
	return e.RunContext(context.Background())
}

// RunContext executes the replay with cancellation support and returns all replay results.
func (e *Engine) RunContext(ctx context.Context) ([]ReplayResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	// Read recorded records
	records, err := e.store.ListRecords(e.sessionID)
	if err != nil {
		return nil, fmt.Errorf("failed to read recorded records: %w", err)
	}

	if len(records) == 0 {
		return nil, fmt.Errorf("session %s has no recorded records", e.sessionID)
	}

	logger.ReplayEvent("replay_started",
		"session", e.sessionID,
		"record_count", len(records),
		"concurrency", e.pool.concurrency,
	)

	fmt.Printf("Starting replay: %d records, concurrency: %d\n", len(records), e.pool.concurrency)

	if e.sideEffectCh != nil && e.pool.concurrency > 1 {
		return nil, fmt.Errorf("replay db side-effect capture requires concurrency 1")
	}

	var results []ReplayResult
	if e.sideEffectCh != nil {
		results, err = e.executeSequentialWithSideEffects(ctx, records)
		e.dropPendingSideEffects()
		if err != nil {
			return nil, err
		}
	} else {
		results = e.pool.ExecuteContext(ctx, records, e.delay)
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}

	// Save replay records atomically so repeated replays do not accumulate duplicates.
	successCount := 0
	errorCount := 0
	replayedRecords := make([]model.Record, len(results))
	for i := range results {
		if results[i].Error != nil {
			errorCount++
		} else {
			successCount++
		}
		if results[i].Replayed.SessionID == "" {
			results[i].Replayed.SessionID = e.sessionID
		}
		replayedRecords[i] = results[i].Replayed
	}
	if err := e.store.ReplaceReplayRecords(e.sessionID, replayedRecords); err != nil {
		logger.Error("save replay records failed", err, "session", e.sessionID)
		return nil, fmt.Errorf("failed to save replay records: %w", err)
	}

	logger.ReplayEvent("replay_completed",
		"session", e.sessionID,
		"total", len(results),
		"success", successCount,
		"errors", errorCount,
	)

	fmt.Printf("Replay completed: %d succeeded, %d failed\n", successCount, errorCount)
	return results, nil
}

func (e *Engine) executeSequentialWithSideEffects(ctx context.Context, records []model.Record) ([]ReplayResult, error) {
	results := make([]ReplayResult, len(records))

	for i, rec := range records {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		result := e.pool.replayOneContext(ctx, rec)
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		e.flushSideEffects(ctx)
		windowEnd := time.Now().UnixMilli()
		if result.FinishedAt > windowEnd {
			windowEnd = result.FinishedAt
		}
		result.FinishedAt = windowEnd
		result.Replayed.SideEffects = e.takeSideEffectsWindow(result.StartedAt, windowEnd)
		results[i] = result
		if e.delay > 0 && i < len(records)-1 {
			if !sleepWithContext(ctx, e.delay) {
				return nil, ctx.Err()
			}
		}
	}

	return results, nil
}

func (e *Engine) takeSideEffectsWindow(startedAt, finishedAt int64) []model.SideEffect {
	e.drainSideEffects()

	var (
		matched []model.SideEffect
		kept    []model.SideEffect
	)

	for _, effect := range e.pendingSideEffects {
		switch {
		case effect.Timestamp < startedAt:
			logger.Warn("replay orphan side effect dropped",
				"session", e.sessionID,
				"db_type", effect.DatabaseType(),
				"timestamp", effect.Timestamp,
				"query", replaySideEffectQuery(effect),
			)
		case effect.Timestamp <= finishedAt:
			matched = append(matched, effect)
		default:
			kept = append(kept, effect)
		}
	}

	e.pendingSideEffects = kept
	return matched
}

func (e *Engine) dropPendingSideEffects() {
	e.drainSideEffects()
	for _, effect := range e.pendingSideEffects {
		logger.Warn("replay orphan side effect dropped",
			"session", e.sessionID,
			"db_type", effect.DatabaseType(),
			"timestamp", effect.Timestamp,
			"query", replaySideEffectQuery(effect),
		)
	}
	e.pendingSideEffects = nil
}

func replaySideEffectQuery(effect model.SideEffect) string {
	if sql := effect.SQL(); sql != nil {
		return sql.Query
	}
	return ""
}

func (e *Engine) drainSideEffects() {
	for e.sideEffectCh != nil {
		select {
		case effect, ok := <-e.sideEffectCh:
			if !ok {
				e.sideEffectCh = nil
				return
			}
			e.pendingSideEffects = append(e.pendingSideEffects, effect)
		default:
			return
		}
	}
}

func (e *Engine) flushSideEffects(parent context.Context) {
	if e.flusher == nil {
		return
	}

	ctx := parent
	if ctx == nil {
		ctx = context.Background()
	}
	cancel := func() {}
	if e.flushTimeout > 0 {
		ctx, cancel = context.WithTimeout(ctx, e.flushTimeout)
	}
	defer cancel()

	if err := e.flusher.Flush(ctx); err != nil {
		logger.Warn("replay side-effect flush failed", "error", err.Error())
	}
}
