package sdk

// S18/N10: the SDK constants are the one version table. This test fails if a
// published schema's `schema_version` const or `$id` namespace drifts from it.

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestSchemaVersionsMatchSDKConstants(t *testing.T) {
	cases := []struct {
		file   string
		shared bool
		want   int
	}{
		{"finding.schema.json", false, SchemaVersionFinding},
		{"page.schema.json", false, SchemaVersionPage},
		{"scope.schema.json", false, SchemaVersionScope},
		{"config.schema.json", false, SchemaVersionConfig},
		{"evidence.schema.json", false, SchemaVersionEvidence},
		{"report.schema.json", false, SchemaVersionReport},
		{"location.schema.json", false, SchemaVersionLocation},
		{"problem.schema.json", true, 1},
		{"command.schema.json", true, 1},
		{"version.schema.json", true, 1},
	}
	for _, tt := range cases {
		t.Run(tt.file, func(t *testing.T) {
			node := readSchema(t, tt.file, tt.shared)
			props, ok := node["properties"].(map[string]any)
			if !ok {
				t.Fatalf("%s has no properties", tt.file)
			}
			version, ok := props["schema_version"].(map[string]any)
			if !ok {
				t.Fatalf("%s has no schema_version property", tt.file)
			}
			got, ok := version["const"].(float64)
			if !ok || int(got) != tt.want {
				t.Errorf("%s schema_version const = %v, want %d", tt.file, version["const"], tt.want)
			}
			id, _ := node["$id"].(string)
			if tt.shared {
				if !strings.HasPrefix(id, "https://github.com/astr4liteEx/chainkit/schema/") {
					t.Errorf("%s $id = %q, want chainkit's namespace", tt.file, id)
				}
				return
			}
			want := "https://github.com/astr4liteEx/rpt/schema/" + tt.file
			if id != want {
				t.Errorf("%s $id = %q, want %q", tt.file, id, want)
			}
		})
	}
}

func TestPluginDocsNameTheCanonicalSchemaID(t *testing.T) {
	doc, err := os.ReadFile("../docs/plugin-protocol.md")
	if err != nil {
		t.Skipf("docs unavailable: %v", err)
	}
	if !strings.Contains(string(doc), "https://github.com/astr4liteEx/rpt/schema/scope.schema.json") {
		t.Error("plugin protocol does not name the canonical rpt/ $id")
	}
	if strings.Contains(string(doc), "by its `$id` (`https://github.com/astr4liteEx/report/schema/") {
		t.Error("plugin protocol still documents report/ as the canonical $id")
	}
}

func readSchema(t *testing.T, file string, shared bool) map[string]any {
	t.Helper()
	dir := "../schema/"
	if shared {
		dir = "../../chainkit/schema/"
	}
	raw, err := os.ReadFile(dir + file)
	if err != nil {
		t.Skipf("schema folder unavailable: %v", err)
	}
	var node map[string]any
	if err := json.Unmarshal(raw, &node); err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	return node
}
