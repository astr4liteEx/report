package main

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// onATerminal makes report's stdout count as a terminal.
func onATerminal(t *testing.T) {
	t.Helper()
	old := stdoutIsTerminal
	stdoutIsTerminal = func(any) bool { return true }
	t.Cleanup(func() { stdoutIsTerminal = old })
}

const tableIn = `{"kind":"finding","id":"F-002","severity":"low","title":"Banner"}
{"kind":"note","text":"x"}
{"kind":"finding","id":"F-001","severity":"high","title":"SQLi"}
{"kind":"problem","command":"up","path":"a.md","level":"warning","rule":"r","message":"careful"}
`

func TestTablePassesRecordsOnOffATerminal(t *testing.T) {
	fixture(t)
	code, out, _ := runReport(t, tableIn, "table")
	if code != 0 || out != tableIn {
		t.Errorf("exit %d %q", code, out)
	}
	code, out, errOut := runReport(t, tableIn+"oops\n", "table")
	recs, problems := recordLines(out)
	if code != 1 || len(recs) != 3 || len(problems) != 2 || !strings.Contains(problems[1], `"line":5`) || !strings.Contains(errOut, "-:5") {
		t.Errorf("exit %d %q %q", code, out, errOut)
	}
}

// table is a filter: an upstream problem is data, not this command's
// result, so it passes through and the exit status stays 0.
func TestTablePassesUpstreamProblemsOn(t *testing.T) {
	fixture(t)
	const upstream = `{"kind":"problem","command":"up","path":"a.md","level":"error","rule":"r","message":"upstream failed"}` + "\n"
	code, out, _ := runReport(t, upstream, "table")
	if code != 0 || out != upstream {
		t.Errorf("pipe: exit %d %q", code, out)
	}
	code, out, _ = runReport(t, upstream, "--json", "table")
	if code != 0 || out != upstream {
		t.Errorf("--json: exit %d %q", code, out)
	}
	// The command's own malformed input still fails, and the upstream
	// error is still passed on.
	code, out, errOut := runReport(t, upstream+"oops\n", "table")
	recs, problems := recordLines(out)
	if code != 1 || len(recs) != 0 || len(problems) != 2 || !strings.Contains(problems[0], "upstream failed") || !strings.Contains(problems[1], `"line":2`) || !strings.Contains(errOut, "-:2") {
		t.Errorf("malformed: exit %d %q %q", code, out, errOut)
	}
}

func TestTableOnATerminalPassesUpstreamErrorsOn(t *testing.T) {
	fixture(t)
	onATerminal(t)
	code, out, errOut := runReport(t, tableIn+`{"kind":"problem","command":"up","path":"a.md","level":"error","rule":"r","message":"upstream failed"}`+"\n", "table")
	out = ansi.Strip(out)
	if code != 0 || !strings.Contains(out, "SQLi") || !strings.Contains(errOut, "upstream failed") {
		t.Errorf("exit %d\n%s\n%s", code, out, errOut)
	}
}

func TestTableDescribesItselfAsAFilter(t *testing.T) {
	fixture(t)
	code, out, _ := runReport(t, "", "table", "--describe")
	recs := records(t, out)
	if code != 0 || len(recs) != 1 {
		t.Fatalf("exit %d %q", code, out)
	}
	roles, _ := recs[0]["roles"].([]any)
	if len(roles) != 1 || roles[0] != "filter" || !strings.Contains(recs[0]["summary"].(string), "pass them on unchanged elsewhere") {
		t.Errorf("description = %v", recs[0])
	}
}

func TestTableOnATerminal(t *testing.T) {
	fixture(t)
	onATerminal(t)
	code, out, errOut := runReport(t, tableIn, "table")
	out = ansi.Strip(out)
	switch {
	case code != 0:
		t.Errorf("exit %d %q", code, errOut)
	case !strings.Contains(out, "SEVERITY") || !strings.Contains(out, "SQLi"):
		t.Errorf("no findings table:\n%s", out)
	case !strings.Contains(out, "2 findings · high 1 · low 1"):
		t.Errorf("totals not in the report's order:\n%s", out)
	case !strings.HasSuffix(out, `{"kind":"note","text":"x"}`+"\n"):
		t.Errorf("a kind with no table isn't after the tables:\n%s", out)
	case strings.Contains(out, "careful") || !strings.Contains(errOut, "careful"):
		t.Errorf("a problem belongs on stderr only:\n%s\n%s", out, errOut)
	}
}

// recordsPlugin answers --describe as a plugin printing records, then
// runs body.
func recordsPlugin(body string) string {
	return `[ "$1" = --describe ] && { echo '{"summary":"s","output":"records"}'; exit 0; }
` + body
}

func TestPluginOnATerminalShowsTables(t *testing.T) {
	fixture(t)
	onATerminal(t)
	plugins(t, map[string]string{
		"imp": recordsPlugin(`echo '{"kind":"finding","id":"F-9","severity":"high","title":"From imp"}'
echo '{"kind":"x-imp-item","n":1}'
echo '{"kind":"problem","command":"imp","path":"-","level":"warning","rule":"r","message":"half"}'
echo 'imp: warning: half' >&2
exit 3`),
		"raw": `echo '{"kind":"finding","id":"F-9","severity":"high","title":"t"}'`,
	})
	code, out, errOut := runReport(t, "", "imp", "a")
	out = ansi.Strip(out)
	if code != 3 || !strings.Contains(out, "From imp") || !strings.Contains(out, `{"kind":"x-imp-item","n":1}`) ||
		strings.Contains(out, "half") || strings.Count(errOut, "half") != 1 {
		t.Errorf("exit %d\n%s\n%s", code, out, errOut)
	}
	// Without "output":"records", and with what asks for something
	// else, the plugin runs in report's place.
	for _, args := range [][]string{{"raw"}, {"imp", "--json"}, {"--json", "imp"}, {"imp", "--help"}, {"imp", "__complete", ""}} {
		pluginOut.Reset()
		if _, out, _ := runReport(t, "", args...); out != "" || pluginOut.Len() == 0 {
			t.Errorf("report %v wasn't passed through: %q", args, out)
		}
	}
}

func TestPluginTextPassesThrough(t *testing.T) {
	fixture(t)
	onATerminal(t)
	plugins(t, map[string]string{"imp": recordsPlugin(`printf '\nUsage: report imp\n'`)})
	if code, out, _ := runReport(t, "", "imp", "help"); code != 0 || out != "\nUsage: report imp\n" {
		t.Errorf("exit %d %q", code, out)
	}
}

func TestPluginBadLineOnATerminal(t *testing.T) {
	fixture(t)
	onATerminal(t)
	plugins(t, map[string]string{"imp": recordsPlugin(`echo '{"kind":"scope","id":"S-1"}'; echo 'cut off {'`)})
	code, out, errOut := runReport(t, "", "imp")
	if code != 1 || !strings.Contains(ansi.Strip(out), "S-1") || !strings.Contains(errOut, "-:2") {
		t.Errorf("exit %d\n%s\n%s", code, out, errOut)
	}
}

func TestPluginKilledOnATerminal(t *testing.T) {
	fixture(t)
	onATerminal(t)
	plugins(t, map[string]string{"imp": recordsPlugin(`echo '{"kind":"scope","id":"S-1"}'; kill -TERM $$`)})
	if code, out, _ := runReport(t, "", "imp"); code != 143 || out != "" {
		t.Errorf("exit %d %q", code, out)
	}
}
