package diff

import (
	"fmt"
	"strings"

	"github.com/zzqDeco/shadiff/internal/dbtype"
	"github.com/zzqDeco/shadiff/internal/model"
)

// CompareDBSideEffects compares SQL database (MySQL/PostgreSQL) side effects.
// When both MySQL and PostgreSQL queries exist in a record pair, each DB type is compared
// independently under sideEffects.db.<dbType> so queries never cross-compare across engines.
func CompareDBSideEffects(original, replay []model.SideEffect) []model.Difference {
	origMySQL := filterByType(original, dbtype.MySQL)
	replayMySQL := filterByType(replay, dbtype.MySQL)
	origPG := filterByType(original, dbtype.Postgres)
	replayPG := filterByType(replay, dbtype.Postgres)

	hasMySQL := len(origMySQL) > 0 || len(replayMySQL) > 0
	hasPG := len(origPG) > 0 || len(replayPG) > 0

	if hasMySQL && hasPG {
		var diffs []model.Difference
		diffs = append(diffs, compareSQLList("sideEffects.db."+dbtype.MySQL, origMySQL, replayMySQL)...)
		diffs = append(diffs, compareSQLList("sideEffects.db."+dbtype.Postgres, origPG, replayPG)...)
		return diffs
	}
	if hasMySQL {
		return compareSQLList("sideEffects.db", origMySQL, replayMySQL)
	}
	if hasPG {
		return compareSQLList("sideEffects.db", origPG, replayPG)
	}
	return nil
}

func compareSQLList(basePath string, origSQL, replaySQL []model.SideEffect) []model.Difference {
	var diffs []model.Difference

	// Compare query count
	if len(origSQL) != len(replaySQL) {
		diffs = append(diffs, model.Difference{
			Kind:     model.DiffDBQueryCount,
			Path:     basePath,
			Expected: len(origSQL),
			Actual:   len(replaySQL),
			Message:  fmt.Sprintf("SQL query count differs: %d vs %d", len(origSQL), len(replaySQL)),
			Severity: model.SeverityError,
		})
	}

	// Compare SQL statements one by one (paired by order)
	minLen := len(origSQL)
	if len(replaySQL) < minLen {
		minLen = len(replaySQL)
	}

	for i := 0; i < minLen; i++ {
		path := fmt.Sprintf("%s[%d]", basePath, i)
		origPayload := origSQL[i].SQL()
		replayPayload := replaySQL[i].SQL()

		// Normalize SQL before comparing
		origQuery := normalizeSQL(origPayload.Query)
		replayQuery := normalizeSQL(replayPayload.Query)

		if origQuery != replayQuery {
			diffs = append(diffs, model.Difference{
				Kind:     model.DiffDBQuery,
				Path:     path + ".query",
				Expected: origPayload.Query,
				Actual:   replayPayload.Query,
				Message:  "SQL statement differs",
				Severity: model.SeverityError,
			})
		}
	}

	return diffs
}

// normalizeSQL normalizes a SQL statement for comparison while preserving
// exact case and whitespace inside single-quoted, double-quoted, and backtick literals.
func normalizeSQL(sql string) string {
	var (
		b            strings.Builder
		quote        byte
		pendingSpace bool
		hasToken     bool
	)
	b.Grow(len(sql))

	for i := 0; i < len(sql); i++ {
		ch := sql[i]
		if quote != 0 {
			b.WriteByte(ch)
			if ch == '\\' && (quote == '\'' || quote == '"') && i+1 < len(sql) {
				i++
				b.WriteByte(sql[i])
				continue
			}
			if ch == quote {
				// SQL doubled-quote escape (e.g. '' or "" or ``)
				if i+1 < len(sql) && sql[i+1] == quote {
					i++
					b.WriteByte(sql[i])
					continue
				}
				quote = 0
			}
			continue
		}

		switch ch {
		case ' ', '\t', '\n', '\r', '\f', '\v':
			if hasToken {
				pendingSpace = true
			}
		case '\'', '"', '`':
			if pendingSpace {
				b.WriteByte(' ')
				pendingSpace = false
			}
			quote = ch
			hasToken = true
			b.WriteByte(ch)
		default:
			if pendingSpace {
				b.WriteByte(' ')
				pendingSpace = false
			}
			hasToken = true
			if ch >= 'a' && ch <= 'z' {
				ch -= 'a' - 'A'
			}
			b.WriteByte(ch)
		}
	}

	return b.String()
}

// filterByType filters side effects by the specified DB types
func filterByType(effects []model.SideEffect, dbTypes ...string) []model.SideEffect {
	typeSet := make(map[string]bool)
	for _, t := range dbTypes {
		typeSet[t] = true
	}

	var result []model.SideEffect
	for _, e := range effects {
		if e.Type == model.SideEffectDB && e.SQL() != nil && typeSet[e.DatabaseType()] {
			result = append(result, e)
		}
	}
	return result
}
