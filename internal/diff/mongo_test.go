package diff

import (
	"testing"

	"github.com/zzqDeco/shadiff/internal/model"
)

func testMongoSideEffect(database, collection, operation string) model.SideEffect {
	return model.NewMongoSideEffect(model.MongoSideEffect{
		Database:   database,
		Collection: collection,
		Operation:  operation,
	}, 0)
}

func TestCompareMongoSideEffects_Equal(t *testing.T) {
	original := []model.SideEffect{
		testMongoSideEffect("testdb", "users", "find"),
	}
	replay := []model.SideEffect{
		testMongoSideEffect("testdb", "users", "find"),
	}

	diffs := CompareMongoSideEffects(original, replay)
	if len(diffs) != 0 {
		t.Errorf("expected 0 diffs for equal mongo ops, got %d: %v", len(diffs), diffs)
	}
}

func TestCompareMongoSideEffects_DifferentOperationCount(t *testing.T) {
	original := []model.SideEffect{
		testMongoSideEffect("testdb", "users", "find"),
		testMongoSideEffect("testdb", "orders", "insert"),
	}
	replay := []model.SideEffect{
		testMongoSideEffect("testdb", "users", "find"),
	}

	diffs := CompareMongoSideEffects(original, replay)
	found := false
	for _, d := range diffs {
		if d.Kind == model.DiffMongoOp && d.Path == "sideEffects.mongo" {
			found = true
			if d.Expected != 2 || d.Actual != 1 {
				t.Errorf("expected count 2 vs 1, got %v vs %v", d.Expected, d.Actual)
			}
			break
		}
	}
	if !found {
		t.Error("expected a mongo operation count diff")
	}
}

func TestCompareMongoSideEffects_DifferentCollection(t *testing.T) {
	original := []model.SideEffect{
		testMongoSideEffect("testdb", "users", "find"),
	}
	replay := []model.SideEffect{
		testMongoSideEffect("testdb", "orders", "find"),
	}

	diffs := CompareMongoSideEffects(original, replay)
	found := false
	for _, d := range diffs {
		if d.Message == "MongoDB collection differs" {
			found = true
			if d.Expected != "users" || d.Actual != "orders" {
				t.Errorf("expected users vs orders, got %v vs %v", d.Expected, d.Actual)
			}
			if d.Severity != model.SeverityError {
				t.Errorf("expected severity error, got %s", d.Severity)
			}
			break
		}
	}
	if !found {
		t.Error("expected a collection diff")
	}
}

func TestCompareMongoSideEffects_DifferentOperation(t *testing.T) {
	original := []model.SideEffect{
		testMongoSideEffect("testdb", "users", "find"),
	}
	replay := []model.SideEffect{
		testMongoSideEffect("testdb", "users", "insert"),
	}

	diffs := CompareMongoSideEffects(original, replay)
	found := false
	for _, d := range diffs {
		if d.Message == "MongoDB operation type differs" {
			found = true
			if d.Expected != "find" || d.Actual != "insert" {
				t.Errorf("expected find vs insert, got %v vs %v", d.Expected, d.Actual)
			}
			break
		}
	}
	if !found {
		t.Error("expected an operation type diff")
	}
}

func TestCompareMongoSideEffects_DifferentDatabase(t *testing.T) {
	original := []model.SideEffect{
		testMongoSideEffect("db1", "users", "find"),
	}
	replay := []model.SideEffect{
		testMongoSideEffect("db2", "users", "find"),
	}

	diffs := CompareMongoSideEffects(original, replay)
	found := false
	for _, d := range diffs {
		if d.Message == "MongoDB database differs" {
			found = true
			if d.Expected != "db1" || d.Actual != "db2" {
				t.Errorf("expected db1 vs db2, got %v vs %v", d.Expected, d.Actual)
			}
			if d.Severity != model.SeverityWarning {
				t.Errorf("expected severity warning for database diff, got %s", d.Severity)
			}
			break
		}
	}
	if !found {
		t.Error("expected a database name diff")
	}
}

func TestCompareMongoSideEffects_FiltersNonMongo(t *testing.T) {
	// Non-mongo side effects should be ignored
	original := []model.SideEffect{
		model.NewSQLSideEffect("mysql", "SELECT 1", 0),
		{Type: model.SideEffectHTTP},
	}
	replay := []model.SideEffect{
		model.NewSQLSideEffect("mysql", "SELECT 1", 0),
		{Type: model.SideEffectHTTP},
	}

	diffs := CompareMongoSideEffects(original, replay)
	if len(diffs) != 0 {
		t.Errorf("expected 0 diffs when no mongo effects exist, got %d: %v", len(diffs), diffs)
	}
}

func TestCompareMongoSideEffects_EmptyLists(t *testing.T) {
	diffs := CompareMongoSideEffects(nil, nil)
	if len(diffs) != 0 {
		t.Errorf("expected 0 diffs for empty lists, got %d", len(diffs))
	}
}

func TestCompareMongoSideEffects_ComparesFilterUpdateAndDocuments(t *testing.T) {
	orig := []model.SideEffect{
		model.NewMongoSideEffect(model.MongoSideEffect{
			Database:   "app",
			Collection: "users",
			Operation:  "update",
			Filter:     map[string]any{"id": 1, "active": true},
			Update:     map[string]any{"$set": map[string]any{"role": "member"}},
			Documents:  []any{map[string]any{"name": "ada"}},
			DocCount:   1,
		}, 0),
	}
	repSameNumericTypeDiff := []model.SideEffect{
		model.NewMongoSideEffect(model.MongoSideEffect{
			Database:   "app",
			Collection: "users",
			Operation:  "update",
			Filter:     map[string]any{"id": float64(1), "active": true},
			Update:     map[string]any{"$set": map[string]any{"role": "member"}},
			Documents:  []any{map[string]any{"name": "ada"}},
			DocCount:   1,
		}, 0),
	}
	if diffs := CompareMongoSideEffects(orig, repSameNumericTypeDiff); len(diffs) != 0 {
		t.Fatalf("expected 0 diffs for semantically identical Mongo payloads, got %+v", diffs)
	}

	repDiff := []model.SideEffect{
		model.NewMongoSideEffect(model.MongoSideEffect{
			Database:   "app",
			Collection: "users",
			Operation:  "update",
			Filter:     map[string]any{"id": 2, "active": true},
			Update:     map[string]any{"$set": map[string]any{"role": "admin"}},
			Documents:  []any{map[string]any{"name": "grace"}},
			DocCount:   1,
		}, 0),
	}
	diffs := CompareMongoSideEffects(orig, repDiff)
	if len(diffs) != 3 {
		t.Fatalf("expected 3 structural Mongo diffs (filter/update/documents), got %d: %+v", len(diffs), diffs)
	}
	wantPaths := []string{
		"sideEffects.mongo[0].filter.id",
		"sideEffects.mongo[0].update.$set.role",
		"sideEffects.mongo[0].documents[0].name",
	}
	for i, wantPath := range wantPaths {
		if diffs[i].Path != wantPath || diffs[i].Kind != model.DiffMongoOp {
			t.Fatalf("diff[%d] = (%s, %s), want (%s, %s)", i, diffs[i].Kind, diffs[i].Path, model.DiffMongoOp, wantPath)
		}
	}
}
