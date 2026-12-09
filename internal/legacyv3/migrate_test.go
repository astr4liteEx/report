package legacyv3

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func manifestFor(input []byte, origins ...string) Manifest {
	sum := sha256.Sum256(input)
	m := Manifest{
		Producer:       "rpt",
		ProducerCommit: "533da4e98c411f68408b95becdd398df80a444fc",
		CaptureSHA256:  hex.EncodeToString(sum[:]),
	}
	for i, origin := range origins {
		m.Records = append(m.Records, RecordOrigin{Line: i + 1, Origin: origin})
	}
	return m
}

func values(t *testing.T, b []byte) []any {
	t.Helper()
	var out []any
	for _, line := range bytes.Split(bytes.TrimSpace(b), []byte("\n")) {
		var v any
		d := json.NewDecoder(bytes.NewReader(line))
		d.UseNumber()
		if err := d.Decode(&v); err != nil {
			t.Fatal(err)
		}
		out = append(out, v)
	}
	return out
}

func TestSyntheticCapture(t *testing.T) {
	input, err := os.ReadFile("testdata/captures/synthetic.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("testdata/captures/synthetic.expected.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	manifestBytes, err := os.ReadFile("testdata/captures/synthetic.manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := ParseManifest(manifestBytes)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Convert(input, manifest, "testdata/shared")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(values(t, got), values(t, want)) {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
	inLines, outLines := bytes.Split(input, []byte("\n")), bytes.Split(got, []byte("\n"))
	if !bytes.Equal(inLines[4], outLines[4]) {
		t.Fatalf("extension-owned line was changed: %s", outLines[4])
	}
}

func TestCapturedFindingGet(t *testing.T) {
	input, err := os.ReadFile("testdata/captures/rpt-finding-get.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	manifestBytes, err := os.ReadFile("testdata/captures/rpt-finding-get.manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := ParseManifest(manifestBytes)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Convert(input, manifest, "testdata/shared")
	if err != nil {
		t.Fatal(err)
	}
	before, after := values(t, input), values(t, got)
	if len(before) != 3 || len(after) != len(before) {
		t.Fatalf("unexpected record counts: %d, %d", len(before), len(after))
	}
	for i := range before {
		r := after[i].(map[string]any)
		if r["schema_version"] != json.Number("3") {
			t.Fatalf("line %d was not labelled v3", i+1)
		}
		delete(r, "schema_version")
		if !reflect.DeepEqual(before[i], r) {
			t.Fatalf("line %d changed more than its version", i+1)
		}
	}
}

func TestManifestParsingIsStrict(t *testing.T) {
	for _, bad := range []string{
		`{"producer":"rpt","producer":"rpt"}`,
		`{"producer":"rpt","typo":"ignored"}`,
		`{"records":[{"line":1,"origin":"rpt","schema_versions":{"finding":{"min":0}}}]}`,
		`{"records":[{"line":1,"origin":"rpt","schema_versions":{"finding":{"max":null}}}]}`,
		`{"records":[{"line":1,"origin":"rpt","schema_versions":{"finding":{"min":3,"other":1}}}]}`,
		`{"records":[{"line":1,"origin":"rpt","schema_versions":{"finding":{"min":1,"min":3}}}]}`,
		`{} {}`,
	} {
		if _, err := ParseManifest([]byte(bad)); err == nil {
			t.Errorf("accepted invalid manifest %s", bad)
		}
	}
}

func TestSharedCommandVocabulary(t *testing.T) {
	v, err := loadSchemas("testdata/shared")
	if err != nil {
		t.Fatal(err)
	}
	// These are the role and source values used by other tools' help records.
	// The old rpt schema rejected them; the shared contract must accept them.
	for _, role := range []string{"source", "filter", "converter", "checker", "sink", "renderer"} {
		record := map[string]any{
			"kind": "command", "name": "scan", "source": "extension",
			"summary": "Scan input", "roles": []string{role},
		}
		if err := validate(v.new["command"], record); err != nil {
			t.Errorf("shared schema rejected %s: %v", role, err)
		}
	}
	for _, role := range []string{"source", "sink"} {
		record := map[string]any{
			"kind": "command", "name": "scan", "source": "builtin",
			"summary": "Scan input", "roles": []string{role},
		}
		if err := validate(v.old["command"], record); err == nil {
			t.Errorf("expected legacy schema to reject %s", role)
		}
	}
	for _, field := range []map[string]any{
		{"source": "plugin"},
		{"source": "builtin", "roles": []string{"writer"}},
	} {
		record := map[string]any{"kind": "command", "name": "scan", "summary": "Scan input"}
		for k, value := range field {
			record[k] = value
		}
		if err := validate(v.new["command"], record); err == nil {
			t.Errorf("shared schema accepted legacy vocabulary %v", field)
		}
	}
}

func TestCRLFBlankLinesAndStandaloneOwnedKinds(t *testing.T) {
	input := []byte("\r\n" +
		`{"kind":"config"}` + "\r\n" +
		`{"kind":"evidence","exists":true}` + "\r\n" +
		`{"kind":"location","path":"/reports/example"}` + "\r\n" +
		`{"kind":"page","id":"P-001","title":"Intro","body":"Text"}` + "\r\n" +
		`{"kind":"scope","id":"S-1","host":"192.0.2.1"}` + "\r\n")
	m := manifestFor(input, "rpt", "rpt", "rpt", "rpt", "rpt")
	for i := range m.Records {
		m.Records[i].Line++
	}
	got, err := Convert(input, m, "testdata/shared")
	if err != nil {
		t.Fatal(err)
	}
	records := values(t, got)
	if len(records) != 5 {
		t.Fatalf("got %d records", len(records))
	}
	for _, r := range records {
		if r.(map[string]any)["schema_version"] != json.Number("3") {
			t.Fatalf("missing version on %v", r)
		}
	}
}

func TestRefusesAmbiguousOrInvalidRecords(t *testing.T) {
	validFinding := `{"kind":"finding","title":"Example","severity":"high","targets":[]}`
	validProblem := `{"kind":"problem","path":"-","rule":"input","level":"error","message":"bad"}`
	legacyCommand := `{"kind":"command","name":"x","source":"plugin","summary":"x","requires":{"schema_version":{"min":3}}}`
	tests := []struct {
		name   string
		input  string
		origin string
		change func(*Manifest)
	}{
		{"missing provenance", validFinding, "rpt", func(m *Manifest) { m.ProducerCommit = "" }},
		{"unknown build", validFinding, "rpt", func(m *Manifest) { m.ProducerCommit = strings.Repeat("a", 40) }},
		{"digest mismatch", validFinding, "rpt", func(m *Manifest) { m.CaptureSHA256 = strings.Repeat("0", 64) }},
		{"missing line origin", validFinding, "rpt", func(m *Manifest) { m.Records = nil }},
		{"duplicate origin", validFinding, "rpt", func(m *Manifest) { m.Records = append(m.Records, m.Records[0]) }},
		{"unknown origin", validFinding, "unknown", nil},
		{"unknown kind claimed by rpt", `{"kind":"x-extension"}`, "rpt", nil},
		{"known kind not identified", validFinding, "unchanged", nil},
		{"legacy schema failure", `{"kind":"finding","title":"broken","severity":"high","targets":"invalid"}`, "rpt", nil},
		{"other version", `{"kind":"finding","schema_version":1,"title":"Example","severity":"high","targets":[]}`, "rpt", nil},
		{"bad embedded version", `{"kind":"finding","title":"Example","severity":"high","targets":[{"scope":"S-1","row":{"kind":"scope","id":"S-1","host":"example","schema_version":1}}]}`, "rpt", nil},
		{"duplicate member", `{"kind":"finding","kind":"scope","id":"S-1","host":"example"}`, "rpt", nil},
		{"not an object", `[]`, "rpt", nil},
		{"old version isn't v3", `{"kind":"version","version":"dev","schema_version":2,"format":2}`, "rpt", nil},
		{"preexisting advertisement", `{"kind":"version","version":"dev","schema_version":3,"format":2,"schema_versions":{"version":9}}`, "rpt", nil},
		{"new schema rejects blank rule", `{"kind":"problem","path":"-","rule":" ","level":"error","message":"bad"}`, "rpt", nil},
		{"ambiguous old requirement", legacyCommand, "rpt", nil},
		{"unreviewed per-kind member", `{"kind":"command","name":"x","source":"plugin","summary":"x","requires":{"schema_versions":{"finding":{"min":3}}}}`, "rpt", nil},
		{"no review for requirement", legacyCommand, "rpt", func(m *Manifest) {
			m.Records[0].SchemaVersions = map[string]Range{"finding": {Min: 3}}
		}},
		{"invalid reviewed range", legacyCommand, "rpt", func(m *Manifest) {
			m.Records[0].Review = "Reviewed"
			m.Records[0].SchemaVersions = map[string]Range{"finding": {Min: 4, Max: 3}}
		}},
		{"preserve old command collision", validProblem[:len(validProblem)-1] + `,"command":"validate","x-rpt-legacy-command":"existing"}`, "rpt", nil},
		{"preserve old requirement collision", legacyCommand[:len(legacyCommand)-1] + `,"x-rpt-legacy-schema-version":4}`, "rpt", func(m *Manifest) {
			m.Records[0].Review = "Reviewed"
			m.Records[0].SchemaVersions = map[string]Range{"finding": {Min: 3}}
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			input := []byte(tc.input + "\n")
			m := manifestFor(input, tc.origin)
			if tc.change != nil {
				tc.change(&m)
			}
			got, err := Convert(input, m, "testdata/shared")
			if err == nil || len(got) != 0 {
				t.Fatalf("expected failure without partial output; got %q, %v", got, err)
			}
		})
	}
}

func TestSharedSchemasArePinnedAndAvailable(t *testing.T) {
	input := []byte(`{"kind":"problem","path":"-","rule":"input","level":"error","message":"bad"}` + "\n")
	m := manifestFor(input, "rpt")
	if _, err := Convert(input, m, filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("missing shared schemas were accepted")
	}
	dir := t.TempDir()
	for _, kind := range []string{"command", "problem", "version"} {
		p := kind + ".schema.json"
		b, err := os.ReadFile(filepath.Join("testdata", "shared", p))
		if err != nil {
			t.Fatal(err)
		}
		if kind == "problem" {
			b = append(b, ' ')
		}
		if err := os.WriteFile(filepath.Join(dir, p), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Convert(input, m, dir); err == nil {
		t.Fatal("unreviewed shared schema was accepted")
	}
}
