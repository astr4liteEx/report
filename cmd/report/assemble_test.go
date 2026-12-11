package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// brokenAssembleReport is the fixture with a finding that doesn't parse, a
// report.yaml that doesn't parse, and a missing evidence file.
func brokenAssembleReport(t *testing.T) string {
	t.Helper()
	dir := fixture(t)
	writeFile(t, filepath.Join(dir, "findings", "broken.md"), "---\nid: [\n---\n\n## Description\n\nbroken\n")
	writeFile(t, filepath.Join(dir, "report.yaml"), "format: [\n")
	if err := os.Remove(filepath.Join(dir, "findings", "evidence", "F-003-login.png")); err != nil {
		t.Fatal(err)
	}
	return dir
}

// The total stream: the report record comes first, then one warning problem
// for each thing assembly left out, and a broken report still exits 0.
func TestAssembleStreamIsTotal(t *testing.T) {
	brokenAssembleReport(t)
	code, out, errOut := runReport(t, "", "assemble")
	recs := records(t, out)
	if code != 0 || len(recs) < 2 || recs[0]["kind"] != "report" {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	var paths []string
	for _, rec := range recs[1:] {
		if rec["kind"] != "problem" || rec["level"] != "warning" {
			t.Errorf("after the report: %v", rec)
			continue
		}
		paths = append(paths, fmt.Sprint(rec["path"]))
	}
	want := []string{"findings/broken.md", "findings/tls-weak.md", "report.yaml"}
	if strings.Join(paths, " ") != strings.Join(want, " ") {
		t.Errorf("warnings %v, want %v", paths, want)
	}
	if !strings.Contains(errOut, "left out") || !strings.Contains(errOut, "default config is used") {
		t.Errorf("stderr %q", errOut)
	}
}

// --check refuses an error-level report: no report record, only the error
// problems, and exit 1.
func TestAssembleCheckRefusesErrors(t *testing.T) {
	brokenAssembleReport(t)
	code, out, errOut := runReport(t, "", "assemble", "--check")
	recs := records(t, out)
	got := map[string]string{}
	for _, rec := range recs {
		if rec["kind"] == "report" {
			t.Fatalf("--check wrote a report record despite errors: %s", out)
		}
		if rec["kind"] != "problem" || rec["level"] != "error" {
			t.Errorf("--check output: %v", rec)
			continue
		}
		got[fmt.Sprint(rec["path"])+" "+fmt.Sprint(rec["rule"])] = fmt.Sprint(rec["message"])
	}
	for _, key := range []string{
		"findings/broken.md readable",
		"findings/sqli-login.md evidence",
		"report.yaml readable",
	} {
		if _, ok := got[key]; !ok {
			t.Errorf("--check did not report %s: %v", key, got)
		}
	}
	if code != 1 || errOut == "" {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
}

// --check passes warnings: a report with only warning-level problems prints
// the same total stream as the default and exits 0.
func TestAssembleCheckPassesWarnings(t *testing.T) {
	dir := fixture(t)
	appendFile(t, filepath.Join(dir, "report.yaml"), "rules:\n  scopeIDsExist: warning\n")
	code, out, errOut := runReport(t, "", "assemble", "--check")
	recs := records(t, out)
	if code != 0 || len(recs) == 0 || recs[0]["kind"] != "report" {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	for _, rec := range recs[1:] {
		if rec["kind"] != "problem" || rec["level"] != "warning" {
			t.Errorf("after the report: %v", rec)
		}
	}
	if !strings.Contains(errOut, "a renderer would get 3 findings") || !strings.Contains(errOut, "1 warning") {
		t.Errorf("--check summary: %q", errOut)
	}
	if code, _, _ := runReport(t, "", "validate"); code != 0 {
		t.Error("the warning-only fixture should pass validate")
	}
}

// The first record is the report, so a first-record-only consumer works; a
// tolerant consumer can read every record and find the report after warnings.
func TestAssemblePipelineConsumers(t *testing.T) {
	fixture(t)
	code, out, errOut := runReport(t, "", "assemble")
	if code != 0 {
		t.Fatalf("assemble: exit %d, stderr %q", code, errOut)
	}
	recs := records(t, out)
	if len(recs) < 2 || recs[0]["kind"] != "report" {
		t.Fatalf("stream %q", out)
	}

	first := runSh(t, `IFS= read -r rec
case "$rec" in
  *'"kind":"report"'*) printf 'report\n' ;;
  *) printf 'other\n' ;;
esac`, out)
	if first != "report\n" {
		t.Errorf("a first-record-only consumer got %q", first)
	}

	tolerant := runSh(t, `reports=0
warnings=0
while IFS= read -r rec; do
  case "$rec" in
    *'"kind":"report"'*) reports=$((reports+1)) ;;
    *'"kind":"problem"'*) warnings=$((warnings+1)) ;;
  esac
done
printf 'reports=%s warnings=%s\n' "$reports" "$warnings"`, out)
	if want := fmt.Sprintf("reports=1 warnings=%d\n", len(recs)-1); tolerant != want {
		t.Errorf("a tolerant consumer got %q, want %q", tolerant, want)
	}
}

// --describe states the stream contract and the optional check mode.
func TestAssembleDescribeStatesStreamContract(t *testing.T) {
	fixture(t)
	code, out, errOut := runReport(t, "", "assemble", "--describe")
	recs := records(t, out)
	if code != 0 || len(recs) != 1 {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	summary, _ := recs[0]["summary"].(string)
	usage, _ := recs[0]["usage"].(string)
	if !strings.Contains(summary, "warning problem") || !strings.Contains(summary, "--check") || !strings.Contains(usage, "--check") {
		t.Errorf("describe: %v", recs[0])
	}
	_, help, _ := runReport(t, "", "assemble", "--help")
	if !strings.Contains(help, "no report record") || !strings.Contains(help, "--check") {
		t.Errorf("help: %q", help)
	}
}

func appendFile(t *testing.T, path, text string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(text); err != nil {
		t.Fatal(err)
	}
}

func runSh(t *testing.T, script, stdin string) string {
	t.Helper()
	cmd := exec.Command("/bin/sh", "-c", script)
	cmd.Stdin = strings.NewReader(stdin)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("sh: %v", err)
	}
	return string(out)
}
