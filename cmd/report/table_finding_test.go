package main

import (
	"reflect"
	"strings"
	"testing"
)

const tableFindingIn = `{"kind":"finding","title":"Outdated or unsupported software","severity":"high","sections":{"description":"A standing description.","remediation":"A standing remediation."},"x-kb":{"id":"kb_01","slug":"outdated-software"},"x-table":{"schema_version":1,"rows":[{"kind":"inventory-summary","finding":"software","product":"Example Reader","version":"1.4.0","cves":{"total":2,"top":[{"id":"CVE-2099-0001"},{"id":"CVE-2099-0002"}]},"unsupported":"yes","support":{"ends":"2099-01-31"},"targets":[{"asset_id":"A-001","hostname":"app.example.test","ips":["192.0.2.10"],"id":"SW-001"},{"asset_id":"A-002","hostname":"db.example.test","ips":["192.0.2.11"],"id":"SW-002"}]},{"kind":"inventory-summary","finding":"software","software":"Example Tool | Alt","version":"2.0","cves":["CVE-2099-0003"],"unsupported":"no","eol_date":"2099-12-31","affected_assets":["app.example.test",{"name":"db.example.test"}]}]}}
`

const tableFindingSection = `| Software | Version | CVEs | Unsupported | EoL Date | Affected assets |
| --- | --- | --- | --- | --- | --- |
| Example Reader | 1.4.0 | 2 total: CVE-2099-0001, CVE-2099-0002 | Yes | 2099-01-31 | app.example.test, db.example.test |
| Example Tool \| Alt | 2.0 | CVE-2099-0003 | No | 2099-12-31 | app.example.test, db.example.test |`

func TestFindingTableRendersTheNeutralRows(t *testing.T) {
	fixture(t)
	code, out, errOut := runReport(t, tableFindingIn, "finding", "table")
	recs := records(t, out)
	if code != 0 || len(recs) != 1 || errOut != "" {
		t.Fatalf("exit %d, %d records, stderr %q\n%s", code, len(recs), errOut, out)
	}
	rec := recs[0]
	if _, ok := rec["x-table"]; ok {
		t.Fatalf("x-table was not consumed: %#v", rec)
	}
	sections, _ := rec["sections"].(map[string]any)
	if sections["description"] != "A standing description." || sections["remediation"] != "A standing remediation." {
		t.Fatalf("prose changed: %#v", sections)
	}
	if sections["Outdated and unsupported"] != tableFindingSection {
		t.Fatalf("section = %q", sections["Outdated and unsupported"])
	}
	wantTargets := []any{map[string]any{"host": "app.example.test"}, map[string]any{"host": "db.example.test"}}
	if !reflect.DeepEqual(rec["targets"], wantTargets) {
		t.Fatalf("targets = %#v, want %#v", rec["targets"], wantTargets)
	}
	if !reflect.DeepEqual(rec["x-kb"], map[string]any{"id": "kb_01", "slug": "outdated-software"}) {
		t.Fatalf("x-kb changed: %#v", rec["x-kb"])
	}
}

func TestFindingTableEmptyRowsWritesTheHeader(t *testing.T) {
	fixture(t)
	in := `{"kind":"finding","title":"Empty","severity":"low","x-table":{"schema_version":1,"rows":[]}}` + "\n"
	code, out, _ := runReport(t, in, "finding", "table")
	recs := records(t, out)
	if code != 0 || len(recs) != 1 {
		t.Fatalf("exit %d %q", code, out)
	}
	section := recs[0]["sections"].(map[string]any)["Outdated and unsupported"]
	if section != "| Software | Version | CVEs | Unsupported | EoL Date | Affected assets |\n| --- | --- | --- | --- | --- | --- |" {
		t.Fatalf("empty section = %q", section)
	}
	if targets := recs[0]["targets"].([]any); len(targets) != 0 {
		t.Fatalf("empty targets = %#v", targets)
	}
}

func TestFindingTableRefusesOneFindingAndKeepsTheStream(t *testing.T) {
	fixture(t)
	bad := `{"kind":"finding","title":"Bad","severity":"low","x-table":{"schema_version":1,"rows":[{"targets":"not a list"}]}}` + "\n"
	good := `{"kind":"finding","title":"Good","severity":"high","targets":[{"host":"10.0.0.5"}]}` + "\n"
	code, out, _ := runReport(t, bad+good, "finding", "table")
	recs := records(t, out)
	if code != 1 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	if len(recs) != 2 || recs[0]["title"] != "Good" || recs[1]["kind"] != "problem" || recs[1]["rule"] != "table" {
		t.Fatalf("records = %#v", recs)
	}
	if strings.Contains(out, `"title":"Bad"`) {
		t.Fatalf("a refused finding was written: %s", out)
	}
}

func TestFindingTablePassesOtherRecordsOn(t *testing.T) {
	fixture(t)
	other := `{"kind":"note","text":"keep me"}` + "\n"
	plain := `{"kind":"finding","title":"Already rendered","severity":"low"}` + "\n"
	problem := `{"kind":"problem","command":"up","path":"a.md","line":1,"level":"warning","rule":"r","message":"careful"}` + "\n"
	code, out, _ := runReport(t, other+plain+problem, "finding", "table")
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if code != 0 || len(lines) != 3 || lines[0] != strings.TrimSpace(other) || lines[1] != strings.TrimSpace(plain) || lines[2] != strings.TrimSpace(problem) {
		t.Fatalf("exit %d\n%s", code, out)
	}
}
