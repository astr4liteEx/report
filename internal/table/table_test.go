package table

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// fixtureRows are the invented inventory summary rows the old knowledgebase
// table emit was tested with. They exercise the mapped and fallback members,
// the escaped pipe and the two target shapes.
func fixtureRows() []any {
	return []any{
		map[string]any{
			"kind": "inventory-summary", "finding": "software",
			"product": "Example Reader", "version": "1.4.0",
			"cves": map[string]any{"total": float64(2), "top": []any{
				map[string]any{"id": "CVE-2099-0001"}, map[string]any{"id": "CVE-2099-0002"},
			}},
			"unsupported": "yes",
			"support":     map[string]any{"phase": "eol", "ends": "2099-01-31"},
			"targets": []any{
				map[string]any{"asset_id": "A-001", "hostname": "app.example.test", "ips": []any{"192.0.2.10"}, "id": "SW-001"},
				map[string]any{"asset_id": "A-002", "hostname": "db.example.test", "ips": []any{"192.0.2.11"}, "id": "SW-002"},
			},
		},
		map[string]any{
			"kind": "inventory-summary", "finding": "software",
			"software": "Example Tool | Alt", "version": "2.0",
			"cves":        []any{"CVE-2099-0003"},
			"unsupported": "no", "eol_date": "2099-12-31",
			"affected_assets": []any{"app.example.test", map[string]any{"name": "db.example.test"}},
		},
	}
}

func TestSixColumnSpec(t *testing.T) {
	l := SixColumn()
	if l.Section != "Outdated and unsupported" {
		t.Fatalf("section = %q", l.Section)
	}
	got := make([]string, len(l.Columns))
	for i, c := range l.Columns {
		got[i] = c.Header
	}
	want := []string{"Software", "Version", "CVEs", "Unsupported", "EoL Date", "Affected assets"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("columns = %v, want %v", got, want)
	}
	if !l.Equal(SixColumn()) {
		t.Fatal("SixColumn is not equal to itself")
	}
}

// TestRenderMatchesTheCompatibilityShim is the byte-parity gate for replacing
// the knowledgebase `table` emit. old-shim.json is that emit's recorded output
// for fixtureRows: its section and targets must equal this layout's, byte for
// byte in the section.
func TestRenderMatchesTheCompatibilityShim(t *testing.T) {
	got, targets, err := SixColumn().Render(fixtureRows())
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join("testdata", "old-shim.json"))
	if err != nil {
		t.Fatal(err)
	}
	var shim struct {
		Sections map[string]string `json:"sections"`
		Targets  []map[string]any  `json:"targets"`
	}
	if err := json.Unmarshal(raw, &shim); err != nil {
		t.Fatal(err)
	}
	if got != shim.Sections[Section] {
		t.Fatalf("section mismatch\n--- got ---\n%s\n--- want ---\n%s", got, shim.Sections[Section])
	}
	if !reflect.DeepEqual(targets, shim.Targets) {
		t.Fatalf("targets = %#v, want %#v", targets, shim.Targets)
	}
	want, err := os.ReadFile(filepath.Join("testdata", "section.golden.md"))
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Fatalf("section differs from the checked-in golden\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
}

func TestRenderEmptyHasOnlyTheHeader(t *testing.T) {
	got, targets, err := SixColumn().Render(nil)
	if err != nil {
		t.Fatal(err)
	}
	want := "| Software | Version | CVEs | Unsupported | EoL Date | Affected assets |\n| --- | --- | --- | --- | --- | --- |"
	if got != want || len(targets) != 0 {
		t.Fatalf("empty render = %q, %#v", got, targets)
	}
}

func TestRenderRefusesUnreadableRows(t *testing.T) {
	for _, test := range []struct {
		name string
		rows []any
	}{
		{"row not an object", []any{"not a summary"}},
		{"targets not an array", []any{map[string]any{"targets": "app.example.test"}}},
		{"cves not a list", []any{map[string]any{"cves": map[string]any{"top": float64(1)}}}},
		{"port not a number", []any{map[string]any{"targets": []any{map[string]any{"host": "a", "port": "forty"}}}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			text, targets, err := SixColumn().Render(test.rows)
			if err == nil || text != "" || targets != nil {
				t.Fatalf("got %q, %#v, %v; want a refusal with no partial table", text, targets, err)
			}
		})
	}
}

func TestRenderIsDeterministic(t *testing.T) {
	first, firstTargets, err := SixColumn().Render(fixtureRows())
	if err != nil {
		t.Fatal(err)
	}
	second, secondTargets, err := SixColumn().Render(fixtureRows())
	if err != nil {
		t.Fatal(err)
	}
	if first != second || !reflect.DeepEqual(firstTargets, secondTargets) {
		t.Fatal("two renders differ")
	}
}

func TestApplyNeutralMember(t *testing.T) {
	text, targets, err := SixColumn().Apply(map[string]any{
		"schema_version": float64(1),
		"rows":           fixtureRows(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(text, "| Software |") || len(targets) != 2 {
		t.Fatalf("apply = %q, %#v", text, targets)
	}
	for _, value := range []any{
		map[string]any{"schema_version": float64(2), "rows": []any{}},
		map[string]any{"schema_version": float64(1), "rows": "rows"},
		[]any{},
	} {
		if _, _, err := SixColumn().Apply(value); err == nil {
			t.Fatalf("Apply(%#v) did not refuse", value)
		}
	}
}
