package diff

import (
	"testing"

	"github.com/zzqDeco/shadiff/internal/model"
)

func testSQLSideEffect(dbType, query string) model.SideEffect {
	return model.NewSQLSideEffect(dbType, query, 0)
}

func TestCompareDBSideEffects_Equal(t *testing.T) {
	original := []model.SideEffect{
		testSQLSideEffect("mysql", "SELECT * FROM users"),
		testSQLSideEffect("postgres", "INSERT INTO orders (id) VALUES (1)"),
	}
	replay := []model.SideEffect{
		testSQLSideEffect("mysql", "SELECT * FROM users"),
		testSQLSideEffect("postgres", "INSERT INTO orders (id) VALUES (1)"),
	}

	diffs := CompareDBSideEffects(original, replay)
	if len(diffs) != 0 {
		t.Errorf("expected 0 diffs for equal SQL ops, got %d: %v", len(diffs), diffs)
	}
}

func TestCompareDBSideEffects_DifferentQueryCount(t *testing.T) {
	original := []model.SideEffect{
		testSQLSideEffect("mysql", "SELECT 1"),
		testSQLSideEffect("mysql", "SELECT 2"),
	}
	replay := []model.SideEffect{
		testSQLSideEffect("mysql", "SELECT 1"),
	}

	diffs := CompareDBSideEffects(original, replay)
	found := false
	for _, d := range diffs {
		if d.Kind == model.DiffDBQueryCount {
			found = true
			if d.Expected != 2 || d.Actual != 1 {
				t.Errorf("expected count 2 vs 1, got %v vs %v", d.Expected, d.Actual)
			}
			break
		}
	}
	if !found {
		t.Error("expected a DiffDBQueryCount diff")
	}
}

func TestCompareDBSideEffects_DifferentSQL(t *testing.T) {
	original := []model.SideEffect{
		testSQLSideEffect("mysql", "SELECT * FROM users"),
	}
	replay := []model.SideEffect{
		testSQLSideEffect("mysql", "SELECT * FROM orders"),
	}

	diffs := CompareDBSideEffects(original, replay)
	if len(diffs) != 1 {
		t.Fatalf("expected 1 diff, got %d: %v", len(diffs), diffs)
	}
	if diffs[0].Kind != model.DiffDBQuery {
		t.Errorf("expected kind %s, got %s", model.DiffDBQuery, diffs[0].Kind)
	}
	if diffs[0].Message != "SQL statement differs" {
		t.Errorf("unexpected message: %s", diffs[0].Message)
	}
}

func TestCompareDBSideEffects_SQLNormalization(t *testing.T) {
	// Extra whitespace and different casing should be normalized away
	original := []model.SideEffect{
		testSQLSideEffect("mysql", "SELECT  *  FROM   users"),
	}
	replay := []model.SideEffect{
		testSQLSideEffect("mysql", "select * from users"),
	}

	diffs := CompareDBSideEffects(original, replay)
	if len(diffs) != 0 {
		t.Errorf("expected 0 diffs after SQL normalization, got %d: %v", len(diffs), diffs)
	}
}

func TestCompareDBSideEffects_MixedDBTypes(t *testing.T) {
	// Only mysql and postgres should be filtered; mongo should be ignored
	original := []model.SideEffect{
		testSQLSideEffect("mysql", "SELECT 1"),
		model.NewMongoSideEffect(model.MongoSideEffect{Collection: "users", Operation: "find"}, 0),
		{Type: model.SideEffectHTTP},
	}
	replay := []model.SideEffect{
		testSQLSideEffect("mysql", "SELECT 1"),
		model.NewMongoSideEffect(model.MongoSideEffect{Collection: "users", Operation: "find"}, 0),
		{Type: model.SideEffectHTTP},
	}

	diffs := CompareDBSideEffects(original, replay)
	if len(diffs) != 0 {
		t.Errorf("expected 0 diffs (mongo and HTTP filtered out), got %d: %v", len(diffs), diffs)
	}
}

func TestCompareDBSideEffects_EmptyLists(t *testing.T) {
	diffs := CompareDBSideEffects(nil, nil)
	if len(diffs) != 0 {
		t.Errorf("expected 0 diffs for empty lists, got %d", len(diffs))
	}
}

func TestNormalizeSQL(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{"trims whitespace", "  SELECT 1  ", "SELECT 1"},
		{"collapses spaces", "SELECT  *  FROM   users", "SELECT * FROM USERS"},
		{"uppercases", "select * from users", "SELECT * FROM USERS"},
		{"handles tabs and newlines", "SELECT\n\t*\n\tFROM users", "SELECT * FROM USERS"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := normalizeSQL(tt.input)
			if got != tt.expected {
				t.Errorf("normalizeSQL(%q) = %q, want %q", tt.input, got, tt.expected)
			}
		})
	}
}

func TestNormalizeSQL_PreservesQuotedLiteralCaseAndSpaces(t *testing.T) {
	orig := "select  name  from users where name = 'Alice  Smith' and tag = \"Dev  Team\""
	same := "SELECT name FROM users WHERE name = 'Alice  Smith' AND tag = \"Dev  Team\""
	diffCase := "SELECT name FROM users WHERE name = 'alice  smith' AND tag = \"Dev  Team\""

	if normalizeSQL(orig) != normalizeSQL(same) {
		t.Fatalf("expected equivalent SQL to match:\n%q\nvs\n%q", normalizeSQL(orig), normalizeSQL(same))
	}
	if normalizeSQL(orig) == normalizeSQL(diffCase) {
		t.Fatalf("expected literal case difference to be preserved: %q", normalizeSQL(orig))
	}

	escaped := normalizeSQL("select 'it''s  OK' from dual")
	if escaped != "SELECT 'it''s  OK' FROM DUAL" {
		t.Fatalf("escaped literal = %q", escaped)
	}
}

func TestCompareDBSideEffects_GroupsByDBTypeWhenBothPresent(t *testing.T) {
	original := []model.SideEffect{
		testSQLSideEffect("mysql", "SELECT name FROM users"),
		testSQLSideEffect("postgres", "SELECT tier FROM accounts"),
	}
	// Reversed execution order across mysql/postgres should still match because each DB type compares independently.
	replaySame := []model.SideEffect{
		testSQLSideEffect("postgres", "SELECT tier FROM accounts"),
		testSQLSideEffect("mysql", "SELECT name FROM users"),
	}
	if diffs := CompareDBSideEffects(original, replaySame); len(diffs) != 0 {
		t.Fatalf("expected 0 diffs when mysql and postgres queries match independently, got %+v", diffs)
	}

	// Count mismatch in postgres only should be scoped under sideEffects.db.postgres.
	replayExtraPG := []model.SideEffect{
		testSQLSideEffect("mysql", "SELECT name FROM users"),
		testSQLSideEffect("postgres", "SELECT tier FROM accounts"),
		testSQLSideEffect("postgres", "SELECT 2"),
	}
	diffs := CompareDBSideEffects(original, replayExtraPG)
	if len(diffs) != 1 || diffs[0].Kind != model.DiffDBQueryCount || diffs[0].Path != "sideEffects.db.postgres" {
		t.Fatalf("unexpected grouped diffs: %+v", diffs)
	}
}
