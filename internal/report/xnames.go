package report

import (
	"encoding/json/jsontext"
	"slices"

	"github.com/astr4liteEx/report/sdk"
)

// The versions this report reads and writes, from the SDK's one authoritative
// table.
const (
	SchemaVersion = sdk.SchemaVersionReport // the report kind's own schema version
	FormatVersion = sdk.FormatVersion       // the report format
)

// SchemaVersions maps each kind this report's built-ins may newly produce to
// its current schema version. The shared base kinds are version 1. Forwarded
// records and extension output are not advertised.
var SchemaVersions = map[string]int{
	"command": 1, "config": sdk.SchemaVersionConfig, "evidence": sdk.SchemaVersionEvidence,
	"finding": sdk.SchemaVersionFinding, "location": sdk.SchemaVersionLocation,
	"page": sdk.SchemaVersionPage, "problem": 1, "report": sdk.SchemaVersionReport,
	"scope": sdk.SchemaVersionScope, "version": 1,
}

// An XName is one use of a plugin's name: an x- frontmatter key, scope
// column, config section or record kind, with its value and place.
type XName struct {
	Noun  string // finding, page, scope, config or kinds
	Name  string
	Path  string
	Line  int
	Value jsontext.Value
}

// XNames lists the x- names the report uses, in file order.
func (m *Model) XNames() []XName {
	var out []XName
	for _, k := range Kinds {
		for _, d := range m.docs[k] {
			for _, e := range d.Extra {
				if IsPluginKey(e.Key.Value) {
					out = append(out, XName{k.Name, e.Key.Value, d.Path, e.Key.Line + d.src.HeadLine() - 1, NodeJSON(e.Value)})
				}
			}
		}
	}
	for _, r := range m.Scope.Rows {
		for _, col := range m.Scope.Header {
			if v, ok := r.Extra[col]; ok && IsPluginKey(col) {
				q, _ := jsontext.AppendQuote(nil, v)
				out = append(out, XName{"scope", col, ScopeFile, r.Line, q})
			}
		}
	}
	if m.Config.Err == nil {
		for _, e := range m.Config.src.Entries() {
			if IsPluginKey(e.Key.Value) {
				out = append(out, XName{"config", e.Key.Value, ConfigFile, e.Key.Line, NodeJSON(e.Value)})
			}
		}
	}
	return out
}

// Leveled gives problems the levels the config's rules set, and sorts
// them.
func (m *Model) Leveled(ps []Problem) []Problem { return m.leveled(slices.Clone(ps)) }
