// Package legacyv3 explicitly migrates captures from one reviewed legacy rpt
// build. It is not a record reader and must never be used to infer provenance.
package legacyv3

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

//go:embed schema/legacy-v3/*.schema.json
var legacySchemas embed.FS

const (
	// MaxCapture bounds the memory used by this one-off, all-or-nothing tool.
	MaxCapture = 64 << 20
	maxLine    = 16 << 20
	build      = "533da4e98c411f68408b95becdd398df80a444fc"
)

var rptKinds = []string{"config", "evidence", "finding", "location", "page", "report", "scope"}
var sharedKinds = []string{"command", "problem", "version"}

// Hashes pin validation to the reviewed phase-2 shared schemas, not a
// caller-provided schema with weaker constraints or a later, different version.
var sharedHashes = map[string]string{
	"command": "baa6722142ccfde3dc246475aaf200ffad3147c81d6ccc025cdfbf92dd02eea3",
	"problem": "e55409d54c76467add653fc8d5d9e4872564e60edf74cddeb4521950d798d713",
	"version": "24bafaca488b2a71857c12f7a93e22dd3339be0ba56d23e56dc4925a4d747fa2",
}

// Manifest is an out-of-band attestation, not something inferred from the
// records. Its digest binds it to the exact bytes of the original capture.
type Manifest struct {
	Producer       string         `json:"producer"`
	ProducerCommit string         `json:"producer_commit"`
	CaptureSHA256  string         `json:"capture_sha256"`
	Records        []RecordOrigin `json:"records"`
}

// RecordOrigin identifies every nonblank physical input line. Review and
// SchemaVersions are required together when an old extension requirement is
// translated; an empty reviewed map means that no kinds are required.
type RecordOrigin struct {
	Line           int              `json:"line"`
	Origin         string           `json:"origin"`
	Review         string           `json:"review,omitempty"`
	SchemaVersions map[string]Range `json:"schema_versions,omitempty"`
}

// Range contains inclusive bounds; zero means the corresponding bound is
// absent. The JSON parser rejects explicitly supplied zero bounds.
type Range struct {
	Min int `json:"min,omitempty"`
	Max int `json:"max,omitempty"`
}

func (r *Range) UnmarshalJSON(b []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil || raw == nil {
		return errors.New("range must be an object")
	}
	for k, b := range raw {
		var n int
		if (k != "min" && k != "max") || json.Unmarshal(b, &n) != nil || n < 1 {
			return fmt.Errorf("invalid range member %q", k)
		}
		if k == "min" {
			r.Min = n
		} else {
			r.Max = n
		}
	}
	return nil
}

// ParseManifest rejects unknown members and duplicate keys, so a typo cannot
// silently weaken the provenance or a reviewed extension requirement.
func ParseManifest(b []byte) (Manifest, error) {
	var m Manifest
	if !jsontext.Value(b).IsValid() {
		return m, errors.New("manifest must be valid JSON without duplicate members")
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(&m); err != nil {
		return m, err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return m, errors.New("manifest must contain one object")
	}
	return m, nil
}

type validators struct {
	old map[string]*jsonschema.Schema
	new map[string]*jsonschema.Schema
}

func loadSchemas(dir string) (validators, error) {
	c := jsonschema.NewCompiler()
	c.DefaultDraft(jsonschema.Draft2020)
	c.UseLoader(jsonschema.SchemeURLLoader{}) // every resource must be supplied offline
	legacyIDs := map[string]string{}
	sharedIDs := map[string]string{}
	add := func(data []byte) (string, error) {
		doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
		if err != nil {
			return "", err
		}
		m, ok := doc.(map[string]any)
		if !ok {
			return "", errors.New("schema is not an object")
		}
		id, ok := m["$id"].(string)
		if !ok || id == "" {
			return "", errors.New("schema has no $id")
		}
		return id, c.AddResource(id, doc)
	}
	kinds := append(slices.Clone(rptKinds), sharedKinds...)
	for _, kind := range kinds {
		b, err := legacySchemas.ReadFile(path.Join("schema/legacy-v3", kind+".schema.json"))
		if err != nil {
			return validators{}, err
		}
		id, err := add(b)
		if err != nil {
			return validators{}, fmt.Errorf("legacy %s schema: %w", kind, err)
		}
		legacyIDs[kind] = id
	}
	for _, kind := range sharedKinds {
		b, err := os.ReadFile(filepath.Join(dir, kind+".schema.json"))
		if err != nil {
			return validators{}, err
		}
		sum := sha256.Sum256(b)
		if hex.EncodeToString(sum[:]) != sharedHashes[kind] {
			return validators{}, fmt.Errorf("shared %s schema differs from the reviewed schema", kind)
		}
		id, err := add(b)
		if err != nil {
			return validators{}, fmt.Errorf("shared %s schema: %w", kind, err)
		}
		sharedIDs[kind] = id
	}
	v := validators{old: map[string]*jsonschema.Schema{}, new: map[string]*jsonschema.Schema{}}
	for _, kind := range kinds {
		s, err := c.Compile(legacyIDs[kind])
		if err != nil {
			return validators{}, fmt.Errorf("compile legacy %s schema: %w", kind, err)
		}
		v.old[kind] = s
	}
	for _, kind := range sharedKinds {
		s, err := c.Compile(sharedIDs[kind])
		if err != nil {
			return validators{}, fmt.Errorf("compile shared %s schema: %w", kind, err)
		}
		v.new[kind] = s
	}
	return v, nil
}

func validate(s *jsonschema.Schema, value any) error {
	b, err := json.Marshal(value)
	if err != nil {
		return err
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(b))
	if err != nil {
		return err
	}
	return s.Validate(doc)
}

// Convert validates the complete capture and returns nothing on any error.
// Only its caller's explicit, trusted manifest identifies its legacy records.
func Convert(input []byte, m Manifest, sharedSchemaDir string) ([]byte, error) {
	if len(input) > MaxCapture {
		return nil, errors.New("capture exceeds 64 MiB")
	}
	if m.Producer != "rpt" || m.ProducerCommit != build {
		return nil, errors.New("capture does not identify a reviewed legacy rpt build")
	}
	sum := sha256.Sum256(input)
	if m.CaptureSHA256 != hex.EncodeToString(sum[:]) {
		return nil, errors.New("capture does not match manifest SHA-256")
	}
	origins := make(map[int]RecordOrigin, len(m.Records))
	for _, r := range m.Records {
		if r.Line < 1 {
			return nil, errors.New("invalid manifest line number")
		}
		if _, ok := origins[r.Line]; ok {
			return nil, fmt.Errorf("duplicate manifest line %d", r.Line)
		}
		origins[r.Line] = r
	}
	v, err := loadSchemas(sharedSchemaDir)
	if err != nil {
		return nil, err
	}
	var output bytes.Buffer
	for i, raw := range bytes.Split(input, []byte("\n")) {
		line := i + 1
		raw = bytes.TrimSuffix(raw, []byte("\r"))
		if len(raw) > maxLine {
			return nil, fmt.Errorf("line %d exceeds 16 MiB", line)
		}
		if len(bytes.TrimSpace(raw)) == 0 {
			continue
		}
		entry, ok := origins[line]
		if !ok {
			return nil, fmt.Errorf("line %d has no origin attestation", line)
		}
		delete(origins, line)
		if !jsontext.Value(raw).IsValid() {
			return nil, fmt.Errorf("line %d is invalid JSON or has duplicate members", line)
		}
		var record map[string]any
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		if err := dec.Decode(&record); err != nil || record == nil {
			return nil, fmt.Errorf("line %d is not a JSON object", line)
		}
		kind, ok := record["kind"].(string)
		if !ok || strings.TrimSpace(kind) == "" {
			return nil, fmt.Errorf("line %d has no kind", line)
		}
		known := slices.Contains(rptKinds, kind) || slices.Contains(sharedKinds, kind)
		switch entry.Origin {
		case "unchanged":
			if known || entry.Review != "" || entry.SchemaVersions != nil {
				return nil, fmt.Errorf("line %d: known or reviewed records cannot be left ambiguous", line)
			}
			output.Write(raw)
		case "rpt":
			if !known {
				return nil, fmt.Errorf("line %d: %q is not a known rpt or shared kind", line, kind)
			}
			if err := migrate(record, kind, entry, v); err != nil {
				return nil, fmt.Errorf("line %d: %w", line, err)
			}
			b, err := json.Marshal(record)
			if err != nil {
				return nil, fmt.Errorf("line %d: %w", line, err)
			}
			output.Write(b)
		default:
			return nil, fmt.Errorf("line %d: unknown origin %q", line, entry.Origin)
		}
		output.WriteByte('\n')
	}
	if len(origins) != 0 {
		return nil, errors.New("manifest identifies a blank or nonexistent line")
	}
	return output.Bytes(), nil
}

func oldVersion(r map[string]any, required bool) error {
	v, found := r["schema_version"]
	if !found && !required {
		return nil
	}
	if v != json.Number("3") {
		return errors.New("record is not identified as legacy schema version 3")
	}
	return nil
}

func migrate(r map[string]any, kind string, entry RecordOrigin, v validators) error {
	if err := oldVersion(r, kind == "report" || kind == "version"); err != nil {
		return err
	}
	if err := validate(v.old[kind], r); err != nil {
		return fmt.Errorf("invalid legacy %s: %w", kind, err)
	}
	if slices.Contains(rptKinds, kind) {
		if entry.Review != "" || entry.SchemaVersions != nil {
			return errors.New("unexpected extension requirement review")
		}
		if err := stampOwned(r, kind); err != nil {
			return err
		}
		return validate(v.old[kind], r)
	}
	switch kind {
	case "problem":
		if prior, ok := r["command"]; ok {
			if _, exists := r["x-rpt-legacy-command"]; exists {
				return errors.New("legacy command preservation member already exists")
			}
			r["x-rpt-legacy-command"] = prior
		}
		r["command"] = "rpt"
	case "command":
		if err := migrateCommand(r, entry); err != nil {
			return err
		}
	case "version":
		if _, exists := r["schema_versions"]; exists {
			return errors.New("legacy version already contains schema_versions")
		}
		r["schema_versions"] = map[string]int{
			"command": 1, "problem": 1, "version": 1,
			"config": 3, "evidence": 3, "finding": 3, "location": 3,
			"page": 3, "report": 3, "scope": 3,
		}
	}
	if kind != "command" && (entry.Review != "" || entry.SchemaVersions != nil) {
		return errors.New("unexpected extension requirement review")
	}
	r["schema_version"] = 1
	if err := validate(v.new[kind], r); err != nil {
		return fmt.Errorf("invalid migrated %s: %w", kind, err)
	}
	return nil
}

// stampOwned follows only schema-defined embedded records, never arbitrary
// extension members that merely happen to contain a "kind" property.
func stampOwned(r map[string]any, kind string) error {
	if err := oldVersion(r, kind == "report"); err != nil {
		return err
	}
	r["schema_version"] = 3
	if kind == "report" {
		for field, nestedKind := range map[string]string{"scope": "scope", "findings": "finding", "pages": "page"} {
			for _, item := range r[field].([]any) { // legacy report schema already validated
				if err := stampOwned(item.(map[string]any), nestedKind); err != nil {
					return fmt.Errorf("%s: %w", field, err)
				}
			}
		}
	}
	if kind == "finding" {
		for _, item := range r["targets"].([]any) {
			target := item.(map[string]any)
			if row, ok := target["row"]; ok {
				if err := stampOwned(row.(map[string]any), "scope"); err != nil {
					return fmt.Errorf("target row: %w", err)
				}
			}
		}
	}
	return nil
}

func migrateCommand(r map[string]any, entry RecordOrigin) error {
	if r["source"] == "plugin" {
		r["source"] = "extension"
	}
	if roles, ok := r["roles"].([]any); ok {
		for i, role := range roles {
			if role == "writer" {
				roles[i] = "sink"
			}
		}
	}
	requires, _ := r["requires"].(map[string]any)
	old, hasOld := requires["schema_version"]
	if !hasOld {
		// This was an unknown member in the legacy schema. Treating it as a
		// v1 requirement without review would invent its former meaning.
		if _, exists := requires["schema_versions"]; exists {
			return errors.New("legacy command contains unreviewed schema_versions")
		}
		if entry.Review != "" || entry.SchemaVersions != nil {
			return errors.New("unexpected extension requirement review")
		}
		return nil
	}
	if r["source"] != "extension" || strings.TrimSpace(entry.Review) == "" || entry.SchemaVersions == nil {
		return errors.New("legacy requirement needs an explicit per-kind extension review")
	}
	if _, exists := requires["schema_versions"]; exists {
		return errors.New("legacy command already contains schema_versions")
	}
	if _, exists := r["x-rpt-legacy-schema-version"]; exists {
		return errors.New("legacy requirement preservation member already exists")
	}
	for kind, bounds := range entry.SchemaVersions {
		if strings.TrimSpace(kind) == "" || bounds.Min < 0 || bounds.Max < 0 ||
			(bounds.Min > 0 && bounds.Max > 0 && bounds.Min > bounds.Max) {
			return fmt.Errorf("invalid reviewed range for %q", kind)
		}
	}
	r["x-rpt-legacy-schema-version"] = old
	delete(requires, "schema_version")
	requires["schema_versions"] = entry.SchemaVersions
	return nil
}
