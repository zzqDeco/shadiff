package cmd

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/zzqDeco/shadiff/internal/capture/dbhook"
	"github.com/zzqDeco/shadiff/internal/logger"
	"github.com/zzqDeco/shadiff/internal/model"
	"github.com/zzqDeco/shadiff/internal/replay"
	"github.com/zzqDeco/shadiff/internal/storage"

	"github.com/spf13/cobra"
)

var (
	replaySession     string
	replayTarget      string
	replayConcurrency int
	replayDelay       string
	replayDBProxy     []string
)

var replayCmd = &cobra.Command{
	Use:   "replay",
	Short: "Replay recorded traffic",
	Long: `Read requests from a recorded session, send them sequentially to the target service, and record new responses.

Examples:
  shadiff replay -s abc123 -t http://new-api:9090
  shadiff replay -s "user-module-migration" -t http://localhost:9090 -c 5`,
	RunE: runReplay,
}

func init() {
	replayCmd.Flags().StringVarP(&replaySession, "session", "s", "", "Session ID or name (required)")
	replayCmd.Flags().StringVarP(&replayTarget, "target", "t", "", "Replay target address (required, e.g. http://localhost:9090)")
	replayCmd.Flags().IntVarP(&replayConcurrency, "concurrency", "c", 1, "Concurrency level")
	replayCmd.Flags().StringVar(&replayDelay, "delay", "", "Delay between requests (e.g. 100ms)")
	replayCmd.Flags().StringArrayVar(&replayDBProxy, "db-proxy", nil, "DB proxy (e.g. mysql://:13307->:3306)")

	replayCmd.MarkFlagRequired("session")
	replayCmd.MarkFlagRequired("target")
	rootCmd.AddCommand(replayCmd)
}

func runReplay(cmd *cobra.Command, args []string) error {
	cfg := currentConfig()
	concurrency := effectiveInt(cmd.Flags().Changed("concurrency"), replayConcurrency, cfg.Replay.Concurrency)
	dbProxies, err := resolveReplayDBProxies(cmd.Flags().Changed("db-proxy"), replayDBProxy, cfg)
	if err != nil {
		return err
	}
	if len(dbProxies) > 0 && concurrency > 1 {
		return fmt.Errorf("replay db proxies require concurrency 1, got %d", concurrency)
	}

	// Initialize logger
	if err := logger.Init(currentLogDir(), effectiveLogLevel()); err != nil {
		return fmt.Errorf("failed to initialize logger: %w", err)
	}
	defer logger.Close()

	// Create storage
	store, err := storage.NewFileStore(currentDataDir())
	if err != nil {
		return fmt.Errorf("failed to create storage: %w", err)
	}

	// Find session
	sessionID, err := resolveSession(store, replaySession)
	if err != nil {
		return err
	}

	// Parse delay
	var delay time.Duration
	delayText := replayDelay
	if !cmd.Flags().Changed("delay") && cfg.Replay.DelayMs > 0 {
		delayText = fmt.Sprintf("%dms", cfg.Replay.DelayMs)
	}
	if delayText != "" {
		delay, err = time.ParseDuration(delayText)
		if err != nil {
			return fmt.Errorf("invalid delay: %w", err)
		}
	}

	timeout, err := time.ParseDuration(cfg.Replay.Timeout)
	if err != nil {
		return fmt.Errorf("invalid replay timeout: %w", err)
	}

	baseCtx := cmd.Context()
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	runCtx, stopSignals := signal.NotifyContext(baseCtx, os.Interrupt, syscall.SIGTERM)
	defer stopSignals()

	var (
		sideEffectCh chan model.SideEffect
		hooks        *dbhook.Group
		hookCancel   context.CancelFunc
	)
	if len(dbProxies) > 0 {
		sideEffectCh = make(chan model.SideEffect, 4096)
		hookCtx, cancel := context.WithCancel(runCtx)
		hookCancel = cancel
		hooks, err = startDBHooks(hookCtx, sideEffectCh, dbProxies)
		if err != nil {
			hookCancel()
			return fmt.Errorf("failed to start replay db hooks: %w", err)
		}
		defer hookCancel()
		defer stopDBHooks(hooks)
	}

	// Create replay engine
	engine := replay.NewEngine(store, replay.EngineConfig{
		SessionID:    sessionID,
		TargetURL:    replayTarget,
		Concurrency:  concurrency,
		Timeout:      timeout,
		RetryCount:   cfg.Replay.RetryCount,
		Delay:        delay,
		MaxBodySize:  cfg.Capture.MaxBodySize,
		SideEffectCh: sideEffectCh,
		Flusher:      hooks,
		FlushTimeout: dbhook.DefaultFlushTimeout,
	})

	// Execute replay
	results, err := engine.RunContext(runCtx)
	if err != nil {
		return fmt.Errorf("replay failed: %w", err)
	}

	// Update session status
	session, err := store.Get(sessionID)
	if err != nil {
		logger.Error("load session after replay failed", err, "session", sessionID)
	} else {
		session.Status = model.SessionReplayed
		session.Target = model.EndpointConfig{BaseURL: replayTarget}
		if err := store.Update(session); err != nil {
			logger.Error("update session after replay failed", err, "session", sessionID)
			fmt.Fprintf(os.Stderr, "Warning: failed to update session %s status: %v\n", sessionID, err)
		}
	}

	// Print summary
	errorCount := 0
	for _, r := range results {
		if r.Error != nil {
			errorCount++
		}
	}
	fmt.Printf("\nReplay summary: total %d, succeeded %d, failed %d\n", len(results), len(results)-errorCount, errorCount)

	return nil
}

// resolveSession finds a session by ID or name
func resolveSession(store *storage.FileStore, nameOrID string) (string, error) {
	// Try using as ID first
	sess, err := store.Get(nameOrID)
	if err == nil {
		return sess.ID, nil
	}

	// Search by name
	sessions, err := store.List(&model.SessionFilter{Name: nameOrID})
	if err != nil {
		return "", fmt.Errorf("failed to query sessions: %w", err)
	}
	if len(sessions) == 0 {
		return "", fmt.Errorf("session not found: %s", nameOrID)
	}
	if len(sessions) > 1 {
		fmt.Fprintf(os.Stderr, "Multiple matching sessions found, using the latest: %s (%s)\n", sessions[0].ID, sessions[0].Name)
	}
	return sessions[0].ID, nil
}
