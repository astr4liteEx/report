package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func TestFindingProtocolOnInput(t *testing.T) {
	for _, tc := range []struct {
		name, member string
		valid        bool
	}{
		{"omitted", "", true},
		{"tcp", `,"protocol":"tcp"`, true},
		{"udp", `,"protocol":"udp"`, true},
		{"escaped tcp", `,"protocol":"\u0074cp"`, true},
		{"icmp", `,"protocol":"icmp"`, false},
		{"sctp", `,"protocol":"sctp"`, false},
		{"uppercase", `,"protocol":"TCP"`, false},
		{"empty", `,"protocol":""`, false},
		{"null", `,"protocol":null`, false},
		{"boolean", `,"protocol":true`, false},
		{"array", `,"protocol":["tcp"]`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := fixture(t)
			finding := fmt.Sprintf(`{"kind":"finding","title":"New","severity":"low","targets":[{"scope":"S-20","protocol":"tcp"},{"scope":"S-20"%s}],"sections":{"description":"d","remediation":"r","poc":"p"}}`, tc.member) + "\n"
			stdin := `{"kind":"note"}` + "\n" + finding

			code, out, errOut := runReport(t, stdin, "validate", "-")
			if tc.valid {
				if code != 0 || out != stdin {
					t.Errorf("validate -: exit %d, stdout %q, stderr %q", code, out, errOut)
				}
			} else {
				assertProtocolProblem(t, "validate -", code, out, "-", 2)
			}

			code, out, errOut = runReport(t, stdin, "finding", "add")
			if !tc.valid {
				assertProtocolProblem(t, "finding add", code, out, "-", 2)
				if files, _ := filepath.Glob(filepath.Join(dir, "findings", "F-004*")); len(files) != 0 {
					t.Errorf("invalid finding was written: %v", files)
				}
				return
			}
			recs := records(t, out)
			if code != 0 || len(recs) != 2 || recs[1]["kind"] != "finding" || recs[1]["id"] != "F-004" {
				t.Fatalf("finding add: exit %d, stdout %q, stderr %q", code, out, errOut)
			}
			if code, out, errOut = runReport(t, "", "validate", "F-004"); code != 0 || out != "" {
				t.Errorf("validate added finding: exit %d, stdout %q, stderr %q", code, out, errOut)
			}
		})
	}
}

func assertProtocolProblem(t *testing.T, command string, code int, out, path string, line float64) {
	t.Helper()
	recs := records(t, out)
	if code != 1 || len(recs) != 1 || recs[0]["kind"] != "problem" ||
		recs[0]["level"] != "error" || recs[0]["path"] != path || recs[0]["line"] != line ||
		!strings.Contains(strings.ToLower(fmt.Sprint(recs[0]["message"])), "protocol") {
		t.Errorf("%s: exit %d, output %s", command, code, out)
	}
}

func TestValidateFindingProtocolInReport(t *testing.T) {
	for _, tc := range []struct {
		name, scope, protocol string
		valid                 bool
	}{
		{"existing scope row", "scope: S-20", "icmp", false},
		{"missing scope row", "scope: S-404", "icmp", false},
		{"no scope ID", "host: 10.0.1.5", "icmp", false},
		{"uppercase", "scope: S-20", "TCP", false},
		{"empty", "scope: S-20", "''", false},
		{"null", "scope: S-20", "null", false},
		{"tcp", "scope: S-20", "tcp", true},
		{"udp", "scope: S-20", "udp", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := fixture(t)
			path := filepath.Join(dir, "findings/sqli-login.md")
			original := read(t, path)
			targets := "targets:\n  - {scope: S-12, protocol: tcp}\n  - {" + tc.scope + ", protocol: " + tc.protocol + "}"
			writeFile(t, path, strings.Replace(original, "targets: [{scope: S-12}, {scope: S-14}]", targets, 1))
			if tc.valid {
				code, out, errOut := runReport(t, "", "validate", "F-003")
				if code != 0 || out != "" {
					t.Errorf("validate: exit %d, stdout %q, stderr %q", code, out, errOut)
				}
				return
			}
			code, out, _ := runReport(t, "", "validate")
			found := false
			for _, rec := range records(t, out) {
				if rec["path"] == "findings/sqli-login.md" &&
					strings.Contains(fmt.Sprint(rec["message"]), "target 2") &&
					strings.Contains(strings.ToLower(fmt.Sprint(rec["message"])), "protocol") {
					found = rec["kind"] == "problem" && rec["level"] == "error" && rec["line"] == 4.0
				}
			}
			if code != 1 || !found {
				t.Errorf("validate: exit %d, output %s", code, out)
			}
			code, out, errOut := runReport(t, "", "assemble")
			if code != 0 || strings.Contains(out, `"title":"SQL injection in login"`) || !strings.Contains(errOut, "left out") {
				t.Errorf("assemble: exit %d, stdout %q, stderr %q", code, out, errOut)
			}
		})
	}
}

func TestInvalidProtocolRefusesWholeFindingBatch(t *testing.T) {
	dir := fixture(t)
	stdin := `{"kind":"finding","title":"Good","severity":"low","targets":[{"scope":"S-20","protocol":"udp"}]}` + "\n" +
		`{"kind":"finding","title":"Bad","severity":"low","targets":[{"scope":"S-20","protocol":"icmp"}]}` + "\n"
	code, out, _ := runReport(t, stdin, "finding", "add")
	assertProtocolProblem(t, "finding add", code, out, "-", 2)
	if files, _ := filepath.Glob(filepath.Join(dir, "findings", "F-004*")); len(files) != 0 {
		t.Errorf("part of a refused batch was written: %v", files)
	}
}

func TestFindingAddTargetFlagRejectsInvalidProtocol(t *testing.T) {
	for _, protocol := range []string{"icmp", "TCP", "''", "null"} {
		t.Run(protocol, func(t *testing.T) {
			dir := fixture(t)
			target := "{scope: S-20, protocol: " + protocol + "}"
			code, out, errOut := runReport(t, "", "finding", "add", "--title", "Bad", "--severity", "low", "--target", target)
			if code == 0 || !strings.Contains(strings.ToLower(out+errOut), "protocol") {
				t.Errorf("finding add --target: exit %d, stdout %q, stderr %q", code, out, errOut)
			}
			if files, _ := filepath.Glob(filepath.Join(dir, "findings", "F-004*")); len(files) != 0 {
				t.Errorf("invalid finding was written: %v", files)
			}
			path := filepath.Join(dir, "findings/sqli-login.md")
			before := read(t, path)
			code, out, errOut = runReport(t, "", "finding", "set", "F-003", "targets", target)
			if code == 0 || !strings.Contains(strings.ToLower(out+errOut), "protocol") || read(t, path) != before {
				t.Errorf("finding set targets: exit %d, stdout %q, stderr %q", code, out, errOut)
			}
		})
	}
}

func TestScopeMatchThenFindingAddRejectsInvalidProtocol(t *testing.T) {
	dir := fixture(t)
	stdin := `{"kind":"finding","title":"Scan","severity":"low","targets":[{"host":"10.0.1.5","port":0,"protocol":"icmp"}]}` + "\n"
	code, matched, errOut := runReport(t, stdin, "scope", "match")
	if code != 0 || !strings.Contains(matched, `"scope":"S-20"`) || !strings.Contains(matched, `"protocol":"icmp"`) {
		t.Fatalf("scope match: exit %d, stdout %q, stderr %q", code, matched, errOut)
	}
	code, out, _ := runReport(t, matched, "finding", "add")
	assertProtocolProblem(t, "finding add", code, out, "-", 1)
	if files, _ := filepath.Glob(filepath.Join(dir, "findings", "F-004*")); len(files) != 0 {
		t.Errorf("invalid finding was written: %v", files)
	}
}
