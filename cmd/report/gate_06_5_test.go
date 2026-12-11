package main

import (
	"path/filepath"
	"testing"
)

// TestFindingAddRefusesUnknownVersion checks S6: a consumer validates the
// kind's explicit schema_version before it acts, and a write writes nothing.
func TestFindingAddRefusesUnknownVersion(t *testing.T) {
	dir := fixture(t)
	stdin := `{"kind":"finding","schema_version":4,"title":"Future","severity":"low","targets":[{"scope":"S-12"}]}` + "\n"
	code, out, _ := runReport(t, stdin, "finding", "add")
	recs := records(t, out)
	if code != 1 || len(recs) != 1 || recs[0]["kind"] != "problem" || recs[0]["rule"] != "version" || recs[0]["line"] != 1.0 {
		t.Fatalf("exit %d %s", code, out)
	}
	if m, _ := filepath.Glob(filepath.Join(dir, "findings", "F-004*")); len(m) != 0 {
		t.Error("the unknown-version record was written")
	}
}

// TestVersionGateKeepsTheKnownAndAbsentVersions checks that a current or
// historical record still goes through the gate.
func TestVersionGateKeepsTheKnownAndAbsentVersions(t *testing.T) {
	fixture(t)
	for _, version := range []string{`"schema_version":3,`, ``} {
		stdin := `{"kind":"finding",` + version + `"title":"Known","severity":"low","targets":[{"scope":"S-12"}]}` + "\n"
		code, out, _ := runReport(t, stdin, "finding", "add")
		if code != 0 || len(records(t, out)) != 1 {
			t.Errorf("version %q: exit %d %s", version, code, out)
		}
	}
}

// TestScopeMatchAndFindingTableRefuseUnknownVersion checks the two filters
// that use finding fields, not a pass-through filter.
func TestScopeMatchAndFindingTableRefuseUnknownVersion(t *testing.T) {
	fixture(t)
	stdin := `{"kind":"finding","schema_version":9,"title":"Future","severity":"low","targets":[{"host":"10.0.0.5","port":443}],"x-table":{"schema_version":1,"rows":[]}}` + "\n"
	for _, args := range [][]string{{"scope", "match"}, {"finding", "table"}} {
		code, out, _ := runReport(t, stdin, args...)
		if code != 1 || !hasProblemRule(t, out, "version") {
			t.Errorf("%v: exit %d %s", args, code, out)
		}
	}
}

// TestFindingAddExpectRecords checks the sink-side completeness manifest: a
// stream shorter than the expected count writes nothing.
func TestFindingAddExpectRecords(t *testing.T) {
	dir := fixture(t)
	stdin := `{"kind":"finding","title":"First","severity":"low","targets":[{"scope":"S-12"}]}` + "\n"
	code, out, _ := runReport(t, stdin, "finding", "add", "--expect-records", "2")
	if code != 1 || !hasProblemRule(t, out, "records") {
		t.Fatalf("short stream: exit %d %s", code, out)
	}
	if m, _ := filepath.Glob(filepath.Join(dir, "findings", "F-004*")); len(m) != 0 {
		t.Error("a short stream was written")
	}
	if code, out, _ = runReport(t, stdin, "finding", "add", "--expect-records", "1"); code != 0 || len(records(t, out)) != 1 {
		t.Errorf("exact stream: exit %d %s", code, out)
	}
}

func hasProblemRule(t *testing.T, out, rule string) bool {
	t.Helper()
	for _, rec := range records(t, out) {
		if rec["kind"] == "problem" && rec["rule"] == rule {
			return true
		}
	}
	return false
}
