package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/astr4liteEx/report/internal/legacyv3"
)

func TestRunPreservesInputAndNeverOverwrites(t *testing.T) {
	dir := t.TempDir()
	input := []byte(`{"kind":"problem","path":"-","rule":"input","level":"error","message":"bad","command":"validate"}` + "\n")
	sum := sha256.Sum256(input)
	manifest := legacyv3.Manifest{
		Producer: "rpt", ProducerCommit: "533da4e98c411f68408b95becdd398df80a444fc",
		CaptureSHA256: hex.EncodeToString(sum[:]),
		Records:       []legacyv3.RecordOrigin{{Line: 1, Origin: "rpt"}},
	}
	m, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	in := filepath.Join(dir, "capture.jsonl")
	man := filepath.Join(dir, "manifest.json")
	out := filepath.Join(dir, "migrated.jsonl")
	for name, data := range map[string][]byte{in: input, man: m} {
		if err := os.WriteFile(name, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	args := []string{"--input", in, "--manifest", man, "--shared-schemas", "../../internal/legacyv3/testdata/shared", "--output", out}
	if err := run(args); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(out)
	if err != nil || !strings.Contains(string(got), `"schema_version":1`) || !strings.Contains(string(got), `"command":"rpt"`) {
		t.Fatalf("output %s, error %v", got, err)
	}
	if err := run(args); err == nil {
		t.Fatal("overwrote existing output")
	}
	saved, err := os.ReadFile(in)
	if err != nil || string(saved) != string(input) {
		t.Fatalf("input changed: %s, %v", saved, err)
	}
	again, err := os.ReadFile(out)
	if err != nil || string(again) != string(got) {
		t.Fatalf("existing output changed: %s, %v", again, err)
	}

	// No output is published if even the last record cannot be migrated.
	invalid := append(input, []byte("not JSON\n")...)
	if err := os.WriteFile(in, invalid, 0o600); err != nil {
		t.Fatal(err)
	}
	sum = sha256.Sum256(invalid)
	manifest.CaptureSHA256 = hex.EncodeToString(sum[:])
	manifest.Records = append(manifest.Records, legacyv3.RecordOrigin{Line: 2, Origin: "rpt"})
	m, err = json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(man, m, 0o600); err != nil {
		t.Fatal(err)
	}
	badOut := filepath.Join(dir, "bad.jsonl")
	args[len(args)-1] = badOut
	if err := run(args); err == nil {
		t.Fatal("accepted a malformed final record")
	}
	if _, err := os.Stat(badOut); !os.IsNotExist(err) {
		t.Fatalf("failure published an output: %v", err)
	}
}
