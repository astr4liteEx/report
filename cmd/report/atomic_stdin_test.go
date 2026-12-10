package main

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/astr4liteEx/report/internal/cli"
)

// reportFiles captures every report file, not just the expected new file.
func reportFiles(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		if entry.IsDir() {
			files[rel] = "<directory>"
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		files[rel] = string(data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// guardedInput checks the report and stdout at every read, including the
// final read returning EOF or an I/O error. Each chunk is a complete line.
type guardedInput struct {
	t      *testing.T
	dir    string
	before map[string]string
	out    *bytes.Buffer
	chunks []string
	end    error
	ended  bool
}

func (r *guardedInput) Read(p []byte) (int, error) {
	r.t.Helper()
	if got := reportFiles(r.t, r.dir); !reflect.DeepEqual(got, r.before) {
		r.t.Error("report changed before stdin was fully read")
	}
	if r.out.Len() != 0 {
		r.t.Errorf("stdout written before stdin was fully read: %q", r.out.String())
	}
	if len(r.chunks) == 0 {
		r.ended = true
		return 0, r.end
	}
	n := copy(p, r.chunks[0])
	if n != len(r.chunks[0]) {
		r.t.Fatal("test input chunk exceeds read buffer")
	}
	r.chunks = r.chunks[1:]
	return n, nil
}

func TestAddReadsAllInputBeforeWriting(t *testing.T) {
	const upstreamError = `{"kind":"problem","path":"scan","rule":"parse","level":"error","message":"broken upstream"}`
	const malformedError = `{"kind":"problem","path":"scan","line":"unknown","rule":"parse","level":"error","message":"broken upstream"}`
	const warning = `{"kind":"problem", "path":"scan","rule":"parse","level":"warning","message":"careful"}`
	const note = `{"kind":"note", "keep": "spacing"}`

	for _, command := range []struct {
		name, good string
	}{
		{"finding", `{"kind":"finding","title":"New","severity":"low","targets":[{"scope":"S-12"}]}`},
		{"scope", `{"kind":"scope","host":"192.0.2.123"}`},
	} {
		for _, tc := range []struct {
			name      string
			lines     []string
			end       error
			wantCode  int
			wantLines []string
			changed   bool
			noNewline bool
		}{
			{"error-first", []string{upstreamError, command.good}, io.EOF, 1, []string{upstreamError}, false, false},
			{"error-middle", []string{command.good, upstreamError, warning, note}, io.EOF, 1, []string{upstreamError, warning}, false, false},
			{"error-last", []string{command.good, warning, upstreamError}, io.EOF, 1, []string{warning, upstreamError}, false, false},
			{"error-last-no-newline", []string{command.good, upstreamError}, io.EOF, 1, []string{upstreamError}, false, true},
			{"malformed-error-last", []string{command.good, malformedError}, io.EOF, 1, []string{malformedError}, false, false},
			{"bad-line-last", []string{command.good, "not JSON"}, io.EOF, 1, nil, false, false},
			{"read-error-last", []string{command.good}, errors.New("simulated read error"), 1, nil, false, false},
			{"warning", []string{warning, note, command.good}, io.EOF, 0, nil, true, false},
		} {
			t.Run(command.name+"/"+tc.name, func(t *testing.T) {
				dir := fixture(t)
				before := reportFiles(t, dir)
				var out, errOut bytes.Buffer
				input := &guardedInput{t: t, dir: dir, before: before, out: &out, end: tc.end}
				for i, line := range tc.lines {
					if !tc.noNewline || i < len(tc.lines)-1 {
						line += "\n"
					}
					input.chunks = append(input.chunks, line)
				}
				code := run([]string{command.name, "add"}, input, &out, &errOut)
				if code != tc.wantCode {
					t.Errorf("exit %d, want %d; stdout %q, stderr %q", code, tc.wantCode, out.String(), errOut.String())
				}
				if len(input.chunks) != 0 || !input.ended {
					t.Error("did not read all input")
				}
				changed := !reflect.DeepEqual(reportFiles(t, dir), before)
				if changed != tc.changed {
					t.Errorf("report changed = %v, want %v", changed, tc.changed)
				}
				if tc.wantLines != nil && out.String() != strings.Join(tc.wantLines, "\n")+"\n" {
					t.Errorf("stdout %q, want only the original problems %q", out.String(), tc.wantLines)
				}
				if tc.name == "bad-line-last" {
					recs := records(t, out.String())
					if len(recs) != 1 || recs[0]["kind"] != "problem" || recs[0]["line"] != 2.0 {
						t.Errorf("bad line was not reported: %q", out.String())
					}
				}
				if tc.name == "warning" && (!strings.HasPrefix(out.String(), warning+"\n"+note+"\n") ||
					!strings.Contains(out.String(), `"kind":"`+command.name+`"`)) {
					t.Errorf("warning and note did not pass before the new record: %q", out.String())
				}
			})
		}
	}
}

func TestMalformedUpstreamErrorIsReportedOnTerminal(t *testing.T) {
	var out, errOut bytes.Buffer
	e := &env{
		stdin: strings.NewReader("{\"kind\":\"problem\",\"level\":\"error\",\"line\":\"bad\"}\n"),
		log:   cli.NewLogger(&errOut),
		out:   cli.NewOutput(&out, true, false),
	}
	if _, err := e.readStdin(); !errors.Is(err, errReported) {
		t.Fatalf("readStdin: got %v, want errReported", err)
	}
	if !strings.Contains(errOut.String(), "invalid upstream problem") {
		t.Errorf("malformed upstream problem not reported on stderr: %q", errOut.String())
	}
}
