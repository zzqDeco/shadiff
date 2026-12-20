package diff

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"reflect"
	"sort"
	"strconv"

	"github.com/zzqDeco/shadiff/internal/model"
)

// JSONDiffer is a structured JSON difference comparator
type JSONDiffer struct {
	IgnoreOrder bool     // ignore array order
	RuleSet     *RuleSet // optional rule set for rule-aware unordered array pairing
}

// Compare compares two JSON bodies and returns a list of differences
func (d *JSONDiffer) Compare(expected, actual []byte) []model.Difference {
	ev, err := decodeJSONValue(expected)
	if err != nil {
		// expected is not valid JSON, fall back to byte comparison
		if string(expected) != string(actual) {
			return []model.Difference{{
				Kind:     model.DiffBody,
				Path:     "body",
				Expected: string(expected),
				Actual:   string(actual),
				Message:  "response body mismatch (non-JSON)",
				Severity: model.SeverityError,
			}}
		}
		return nil
	}

	av, err := decodeJSONValue(actual)
	if err != nil {
		return []model.Difference{{
			Kind:     model.DiffBody,
			Path:     "body",
			Expected: string(expected),
			Actual:   string(actual),
			Message:  "recorded response is JSON but replay response is not",
			Severity: model.SeverityError,
		}}
	}

	return d.compareValues("body", ev, av)
}

func decodeJSONValue(data []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()

	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return nil, fmt.Errorf("unexpected trailing data after JSON value")
	}
	return v, nil
}

// compareValues recursively compares two values
func (d *JSONDiffer) compareValues(path string, expected, actual any) []model.Difference {
	if equal, bothNumeric := numbersEqual(expected, actual); bothNumeric {
		if !equal {
			return []model.Difference{{
				Kind:     model.DiffBodyField,
				Path:     path,
				Expected: expected,
				Actual:   actual,
				Message:  fmt.Sprintf("numeric value differs: %v != %v", expected, actual),
				Severity: model.SeverityError,
			}}
		}
		return nil
	}

	// types differ
	if reflect.TypeOf(expected) != reflect.TypeOf(actual) {
		return []model.Difference{{
			Kind:     model.DiffBodyField,
			Path:     path,
			Expected: expected,
			Actual:   actual,
			Message:  fmt.Sprintf("type differs: %T vs %T", expected, actual),
			Severity: model.SeverityError,
		}}
	}

	switch ev := expected.(type) {
	case map[string]any:
		return d.compareObjects(path, ev, actual.(map[string]any))
	case []any:
		return d.compareArrays(path, ev, actual.([]any))
	default:
		if !reflect.DeepEqual(expected, actual) {
			return []model.Difference{{
				Kind:     model.DiffBodyField,
				Path:     path,
				Expected: expected,
				Actual:   actual,
				Message:  fmt.Sprintf("%v != %v", expected, actual),
				Severity: model.SeverityError,
			}}
		}
		return nil
	}
}

func toJSONNumber(v any) (json.Number, bool) {
	switch n := v.(type) {
	case json.Number:
		return n, true
	case int:
		return json.Number(strconv.Itoa(n)), true
	case int32:
		return json.Number(strconv.FormatInt(int64(n), 10)), true
	case int64:
		return json.Number(strconv.FormatInt(n, 10)), true
	case uint:
		return json.Number(strconv.FormatUint(uint64(n), 10)), true
	case uint64:
		return json.Number(strconv.FormatUint(n, 10)), true
	case float32:
		return json.Number(strconv.FormatFloat(float64(n), 'g', -1, 32)), true
	case float64:
		return json.Number(strconv.FormatFloat(n, 'g', -1, 64)), true
	default:
		return "", false
	}
}

func numbersEqual(expected, actual any) (bool, bool) {
	en, eOk := toJSONNumber(expected)
	an, aOk := toJSONNumber(actual)
	if !eOk || !aOk {
		return false, false
	}
	if en.String() == an.String() {
		return true, true
	}
	if ei, err1 := en.Int64(); err1 == nil {
		if ai, err2 := an.Int64(); err2 == nil {
			return ei == ai, true
		}
	}
	if eu, err1 := strconv.ParseUint(en.String(), 10, 64); err1 == nil {
		if au, err2 := strconv.ParseUint(an.String(), 10, 64); err2 == nil {
			return eu == au, true
		}
	}
	if len(en) <= 128 && len(an) <= 128 {
		if er, ok1 := new(big.Rat).SetString(en.String()); ok1 {
			if ar, ok2 := new(big.Rat).SetString(an.String()); ok2 {
				return er.Cmp(ar) == 0, true
			}
		}
	}
	ef, err1 := en.Float64()
	af, err2 := an.Float64()
	return err1 == nil && err2 == nil && ef == af, true
}

// compareObjects compares two JSON objects
func (d *JSONDiffer) compareObjects(path string, expected, actual map[string]any) []model.Difference {
	var diffs []model.Difference

	// collect all keys
	allKeys := make(map[string]bool)
	for k := range expected {
		allKeys[k] = true
	}
	for k := range actual {
		allKeys[k] = true
	}

	// sort keys for stable output
	keys := make([]string, 0, len(allKeys))
	for k := range allKeys {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, k := range keys {
		fieldPath := FormatPath(path, k)
		ev, eExists := expected[k]
		av, aExists := actual[k]

		if eExists && !aExists {
			diffs = append(diffs, model.Difference{
				Kind:     model.DiffBodyField,
				Path:     fieldPath,
				Expected: ev,
				Actual:   nil,
				Message:  "field missing",
				Severity: model.SeverityError,
			})
		} else if !eExists && aExists {
			diffs = append(diffs, model.Difference{
				Kind:     model.DiffBodyField,
				Path:     fieldPath,
				Expected: nil,
				Actual:   av,
				Message:  "extra field",
				Severity: model.SeverityWarning,
			})
		} else {
			diffs = append(diffs, d.compareValues(fieldPath, ev, av)...)
		}
	}

	return diffs
}

// compareArrays compares two JSON arrays
func (d *JSONDiffer) compareArrays(path string, expected, actual []any) []model.Difference {
	var diffs []model.Difference

	if len(expected) != len(actual) {
		diffs = append(diffs, model.Difference{
			Kind:     model.DiffBodyField,
			Path:     path,
			Expected: len(expected),
			Actual:   len(actual),
			Message:  fmt.Sprintf("array length differs: %d vs %d", len(expected), len(actual)),
			Severity: model.SeverityError,
		})
	}

	if d.IgnoreOrder {
		diffs = append(diffs, d.compareArraysUnordered(path, expected, actual)...)
	} else {
		minLen := len(expected)
		if len(actual) < minLen {
			minLen = len(actual)
		}
		for i := 0; i < minLen; i++ {
			itemPath := fmt.Sprintf("%s[%d]", path, i)
			diffs = append(diffs, d.compareValues(itemPath, expected[i], actual[i])...)
		}
	}

	return diffs
}

// compareArraysUnordered compares arrays without order (attempts best-match pairing)
func (d *JSONDiffer) compareArraysUnordered(path string, expected, actual []any) []model.Difference {
	var diffs []model.Difference
	matchedExpected := make([]bool, len(expected))
	used := make([]bool, len(actual))

	// Pass 1: exact matches take priority.
	for i, ev := range expected {
		itemPath := fmt.Sprintf("%s[%d]", path, i)
		for j, av := range actual {
			if used[j] {
				continue
			}
			if len(d.compareValues(itemPath, ev, av)) == 0 {
				used[j] = true
				matchedExpected[i] = true
				break
			}
		}
	}

	// Pass 2: pair remaining elements whose differences are entirely ignored by RuleSet.
	if d.RuleSet != nil {
		for i, ev := range expected {
			if matchedExpected[i] {
				continue
			}
			itemPath := fmt.Sprintf("%s[%d]", path, i)
			for j, av := range actual {
				if used[j] {
					continue
				}
				subDiffs := d.compareValues(itemPath, ev, av)
				if d.allDiffsIgnored(subDiffs) {
					used[j] = true
					matchedExpected[i] = true
					diffs = append(diffs, subDiffs...)
					break
				}
			}
		}
	}

	for i, ev := range expected {
		if !matchedExpected[i] {
			diffs = append(diffs, model.Difference{
				Kind:     model.DiffBodyField,
				Path:     fmt.Sprintf("%s[%d]", path, i),
				Expected: ev,
				Actual:   nil,
				Message:  "array element not found in replay result",
				Severity: model.SeverityError,
			})
		}
	}

	for j, av := range actual {
		if !used[j] {
			diffs = append(diffs, model.Difference{
				Kind:     model.DiffBodyField,
				Path:     fmt.Sprintf("%s[extra]", path),
				Expected: nil,
				Actual:   av,
				Message:  "extra array element in replay result",
				Severity: model.SeverityWarning,
			})
		}
	}

	return diffs
}

func (d *JSONDiffer) allDiffsIgnored(subDiffs []model.Difference) bool {
	if len(subDiffs) == 0 {
		return true
	}
	if d.RuleSet == nil {
		return false
	}
	applied := d.RuleSet.Apply(append([]model.Difference(nil), subDiffs...))
	for _, diff := range applied {
		if !diff.Ignored {
			return false
		}
	}
	return true
}
