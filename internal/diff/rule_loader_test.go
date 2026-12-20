package diff

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/zzqDeco/shadiff/internal/config"
	"github.com/zzqDeco/shadiff/internal/model"
)

func TestRulesFromConfig(t *testing.T) {
	rules := RulesFromConfig([]config.Rule{
		{
			Name:    "ignore_id",
			Kind:    "ignore",
			Paths:   []string{"body.id"},
			Pattern: ".*",
			Matcher: "timestamp",
		},
	})

	if len(rules) != 1 {
		t.Fatalf("len(rules) = %d, want 1", len(rules))
	}
	if rules[0].Name != "ignore_id" || rules[0].Matcher != "timestamp" {
		t.Fatalf("unexpected converted rule: %+v", rules[0])
	}
}

func TestLoadRulesFile_JSONAndYAML(t *testing.T) {
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "rules.json")
	yamlPath := filepath.Join(dir, "rules.yaml")

	if err := os.WriteFile(jsonPath, []byte(`[{"name":"json-rule","kind":"ignore","paths":["body.id"]}]`), 0644); err != nil {
		t.Fatalf("write json rules: %v", err)
	}
	if err := os.WriteFile(yamlPath, []byte("- name: yaml-rule\n  kind: ignore\n  paths:\n    - body.createdAt\n"), 0644); err != nil {
		t.Fatalf("write yaml rules: %v", err)
	}

	jsonRules, err := LoadRulesFile(jsonPath)
	if err != nil {
		t.Fatalf("LoadRulesFile(json) error: %v", err)
	}
	if len(jsonRules) != 1 || jsonRules[0].Name != "json-rule" {
		t.Fatalf("unexpected json rules: %+v", jsonRules)
	}

	yamlRules, err := LoadRulesFile(yamlPath)
	if err != nil {
		t.Fatalf("LoadRulesFile(yaml) error: %v", err)
	}
	if len(yamlRules) != 1 || yamlRules[0].Name != "yaml-rule" {
		t.Fatalf("unexpected yaml rules: %+v", yamlRules)
	}
}

func TestEngine_LimitDiffs(t *testing.T) {
	engine := &Engine{maxDiffs: 1}
	diffs := []model.Difference{
		{Message: "first", Severity: model.SeverityError},
		{Message: "second", Severity: model.SeverityError},
	}

	limited := engine.limitDiffs(diffs, false)
	if len(limited) != 2 {
		t.Fatalf("len(limited) = %d, want 2", len(limited))
	}
	if limited[1].Message != "differences truncated after 1 items" {
		t.Fatalf("unexpected synthetic diff: %+v", limited[1])
	}
}

func TestLoadRulesFile_RejectsInvalidRules(t *testing.T) {
	path := filepath.Join(t.TempDir(), "invalid.json")
	if err := os.WriteFile(path, []byte(`[{"name":"bad","kind":"transform","paths":["body.id"]}]`), 0644); err != nil {
		t.Fatalf("write invalid rules: %v", err)
	}
	if _, err := LoadRulesFile(path); err == nil {
		t.Fatal("expected invalid rule kind to fail LoadRulesFile")
	}
}

func TestRulesFromConfig_CopiesTolerance(t *testing.T) {
	tol := 0.25
	converted := RulesFromConfig([]config.Rule{
		{Name: "tol", Kind: "custom", Paths: []string{"body.x"}, Matcher: "numeric_tolerance", Tolerance: &tol},
	})
	if len(converted) != 1 || converted[0].Tolerance == nil || *converted[0].Tolerance != 0.25 {
		t.Fatalf("converted tolerance = %+v, want 0.25", converted)
	}
	tol = 9.9
	if *converted[0].Tolerance != 0.25 {
		t.Fatal("expected converted tolerance pointer to be cloned")
	}
}

func TestEngine_LimitDiffs_PrioritizesUnignoredErrors(t *testing.T) {
	engine := &Engine{maxDiffs: 2}
	diffs := []model.Difference{
		{Path: "body.ignored1", Severity: model.SeverityError, Ignored: true},
		{Path: "body.ignored2", Severity: model.SeverityError, Ignored: true},
		{Path: "headers.X-Warn", Severity: model.SeverityWarning},
		{Path: "body.realError", Severity: model.SeverityError},
	}

	limited := engine.limitDiffs(diffs, false)
	if len(limited) != 3 {
		t.Fatalf("len(limited) = %d, want 3 (2 kept + truncation marker)", len(limited))
	}
	if limited[0].Path != "body.realError" {
		t.Fatalf("limited[0].Path = %q, want body.realError", limited[0].Path)
	}
	if limited[1].Path != "headers.X-Warn" {
		t.Fatalf("limited[1].Path = %q, want headers.X-Warn", limited[1].Path)
	}
	if limited[2].Message != "differences truncated after 2 items" {
		t.Fatalf("limited[2] = %+v, want truncation notice", limited[2])
	}
}
