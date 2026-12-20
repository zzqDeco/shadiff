package diff

import (
	"fmt"
	"net/textproto"
	"slices"
	"sort"

	"github.com/zzqDeco/shadiff/internal/logger"
	"github.com/zzqDeco/shadiff/internal/model"
	"github.com/zzqDeco/shadiff/internal/storage"
)

// Engine is the diff engine that compares behavioral differences between recorded and replayed records
type Engine struct {
	store         *storage.FileStore
	sessionID     string
	ruleSet       *RuleSet
	jsonDiffer    *JSONDiffer
	maxDiffs      int
	ignoreHeaders map[string]bool
}

// EngineConfig is the diff engine configuration
type EngineConfig struct {
	SessionID     string
	Rules         []Rule
	IgnoreOrder   bool
	IgnoreHeaders []string
	MaxDiffs      int
}

// NewEngine creates a diff engine
func NewEngine(store *storage.FileStore, cfg EngineConfig) *Engine {
	// Build the set of headers to ignore (canonicalized for case-insensitive matching)
	ignoreHeaders := make(map[string]bool)
	for _, h := range DefaultIgnoreHeaders() {
		ignoreHeaders[textproto.CanonicalMIMEHeaderKey(h)] = true
	}
	for _, h := range cfg.IgnoreHeaders {
		ignoreHeaders[textproto.CanonicalMIMEHeaderKey(h)] = true
	}

	// Merge default rules with custom rules.
	allRules := DefaultRules().Rules
	allRules = append(allRules, cfg.Rules...)
	ruleSet := NewRuleSet(allRules,
		TimestampMatcher{},
		UUIDMatcher{},
		NumericToleranceMatcher{Tolerance: 0.001},
	)

	maxDiffs := cfg.MaxDiffs
	if maxDiffs <= 0 {
		maxDiffs = 1000
	}

	return &Engine{
		store:         store,
		sessionID:     cfg.SessionID,
		ruleSet:       ruleSet,
		jsonDiffer:    &JSONDiffer{IgnoreOrder: cfg.IgnoreOrder, RuleSet: ruleSet},
		maxDiffs:      maxDiffs,
		ignoreHeaders: ignoreHeaders,
	}
}

// Run executes the diff comparison and returns a list of diff results
func (e *Engine) Run() ([]model.DiffResult, error) {
	// Load recorded records
	originals, err := e.store.ListRecords(e.sessionID)
	if err != nil {
		return nil, fmt.Errorf("failed to load recorded records: %w", err)
	}

	// Load replay records
	replays, err := e.store.ListReplayRecords(e.sessionID)
	if err != nil {
		return nil, fmt.Errorf("failed to load replay records: %w", err)
	}

	if len(originals) == 0 {
		return nil, fmt.Errorf("session %s has no recorded records", e.sessionID)
	}
	if len(replays) == 0 {
		return nil, fmt.Errorf("session %s has no replay records, please run replay first", e.sessionID)
	}

	// Build replay record index by sequence number
	replayMap := make(map[int]model.Record, len(replays))
	for _, r := range replays {
		replayMap[r.Sequence] = r
	}

	logger.DiffEvent("diff_started",
		"session", e.sessionID,
		"original_count", len(originals),
		"replay_count", len(replays),
	)

	// Compare records one by one
	var results []model.DiffResult
	for _, orig := range originals {
		replay, exists := replayMap[orig.Sequence]
		if !exists {
			results = append(results, model.DiffResult{
				RecordID: orig.ID,
				Sequence: orig.Sequence,
				Request:  orig.Request,
				Match:    false,
				Differences: []model.Difference{{
					Kind:     model.DiffBody,
					Path:     "",
					Message:  "replay record missing",
					Severity: model.SeverityError,
				}},
			})
			continue
		}

		result := e.compareRecords(orig, replay)
		results = append(results, result)
	}

	// Save results
	if err := e.store.SaveResults(e.sessionID, results); err != nil {
		logger.Error("save diff results failed", err)
	}

	logger.DiffEvent("diff_completed",
		"session", e.sessionID,
		"total", len(results),
	)

	return results, nil
}

// compareRecords compares a pair of recorded/replayed records
func (e *Engine) compareRecords(original, replay model.Record) model.DiffResult {
	var diffs []model.Difference

	if replay.Error != "" {
		diffs = []model.Difference{{
			Kind:     model.DiffBody,
			Path:     "",
			Message:  fmt.Sprintf("replay failed: %s", replay.Error),
			Severity: model.SeverityError,
		}}
		return model.DiffResult{
			RecordID:    original.ID,
			Sequence:    original.Sequence,
			Request:     original.Request,
			Match:       false,
			Differences: diffs,
		}
	}

	// 1. Compare status codes
	if original.Response.StatusCode != replay.Response.StatusCode {
		diffs = append(diffs, model.Difference{
			Kind:     model.DiffStatusCode,
			Path:     "statusCode",
			Expected: original.Response.StatusCode,
			Actual:   replay.Response.StatusCode,
			Message:  fmt.Sprintf("status code differs: %d vs %d", original.Response.StatusCode, replay.Response.StatusCode),
			Severity: model.SeverityError,
		})
	}

	// 2. Compare response headers
	diffs = append(diffs, e.compareHeaders(original.Response.Headers, replay.Response.Headers)...)

	// 3. Compare response body (JSON structured diff)
	if len(original.Response.Body) > 0 || len(replay.Response.Body) > 0 {
		bodyDiffs := e.jsonDiffer.Compare(original.Response.Body, replay.Response.Body)
		diffs = append(diffs, bodyDiffs...)
	}

	// 4. Compare side effects semantically through the comparer registry.
	diffs = append(diffs, CompareSideEffects(original.SideEffects, replay.SideEffects)...)

	// Apply rules
	diffs = e.ruleSet.Apply(diffs)

	// Determine match (ignore differences marked by rules)
	match := true
	for _, d := range diffs {
		if !d.Ignored {
			match = false
			break
		}
	}
	diffs = e.limitDiffs(diffs, match)

	return model.DiffResult{
		RecordID:    original.ID,
		Sequence:    original.Sequence,
		Request:     original.Request,
		Match:       match,
		Differences: diffs,
	}
}

func (e *Engine) limitDiffs(diffs []model.Difference, match bool) []model.Difference {
	if len(diffs) <= e.maxDiffs {
		return diffs
	}

	// Prioritize unignored errors first, then unignored warnings/info, then ignored diffs.
	var (
		errorsList []model.Difference
		otherList  []model.Difference
		ignored    []model.Difference
	)
	for _, d := range diffs {
		switch {
		case d.Ignored:
			ignored = append(ignored, d)
		case d.Severity == model.SeverityError:
			errorsList = append(errorsList, d)
		default:
			otherList = append(otherList, d)
		}
	}

	ordered := make([]model.Difference, 0, len(diffs))
	ordered = append(ordered, errorsList...)
	ordered = append(ordered, otherList...)
	ordered = append(ordered, ignored...)

	limited := append([]model.Difference(nil), ordered[:e.maxDiffs]...)
	limited = append(limited, model.Difference{
		Kind:     model.DiffBody,
		Message:  fmt.Sprintf("differences truncated after %d items", e.maxDiffs),
		Severity: model.SeverityInfo,
		Ignored:  match,
	})
	return limited
}

// compareHeaders compares response headers case-insensitively and symmetrically.
func (e *Engine) compareHeaders(expected, actual map[string][]string) []model.Difference {
	expCanon := canonicalizeHeaders(expected)
	actCanon := canonicalizeHeaders(actual)

	allKeysMap := make(map[string]struct{}, len(expCanon)+len(actCanon))
	for k := range expCanon {
		allKeysMap[k] = struct{}{}
	}
	for k := range actCanon {
		allKeysMap[k] = struct{}{}
	}

	keys := make([]string, 0, len(allKeysMap))
	for k := range allKeysMap {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var diffs []model.Difference
	for _, k := range keys {
		if e.ignoreHeaders[k] {
			continue
		}
		ev, eExists := expCanon[k]
		av, aExists := actCanon[k]
		switch {
		case eExists && !aExists:
			diffs = append(diffs, model.Difference{
				Kind:     model.DiffHeader,
				Path:     fmt.Sprintf("headers.%s", k),
				Expected: ev,
				Actual:   nil,
				Message:  fmt.Sprintf("response header missing: %s", k),
				Severity: model.SeverityWarning,
			})
		case !eExists && aExists:
			diffs = append(diffs, model.Difference{
				Kind:     model.DiffHeader,
				Path:     fmt.Sprintf("headers.%s", k),
				Expected: nil,
				Actual:   av,
				Message:  fmt.Sprintf("extra response header: %s", k),
				Severity: model.SeverityWarning,
			})
		case !slices.Equal(ev, av):
			diffs = append(diffs, model.Difference{
				Kind:     model.DiffHeader,
				Path:     fmt.Sprintf("headers.%s", k),
				Expected: ev,
				Actual:   av,
				Message:  fmt.Sprintf("response header differs: %s", k),
				Severity: model.SeverityWarning,
			})
		}
	}

	return diffs
}

func canonicalizeHeaders(headers map[string][]string) map[string][]string {
	if len(headers) == 0 {
		return nil
	}
	rawKeys := make([]string, 0, len(headers))
	for k := range headers {
		rawKeys = append(rawKeys, k)
	}
	sort.Strings(rawKeys)

	result := make(map[string][]string, len(headers))
	for _, k := range rawKeys {
		canon := textproto.CanonicalMIMEHeaderKey(k)
		result[canon] = append(result[canon], headers[k]...)
	}
	return result
}
