package sdk

import (
	"encoding/json/v2"
	"errors"
	"io/fs"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// TestSchemasMatchTypes checks that each published JSON Schema in schema/
// names exactly the fields the Go wire type declares, and requires exactly
// the ones that are never omitted, so the two can't drift apart.
func TestSchemasMatchTypes(t *testing.T) {
	tests := []struct {
		file   string
		path   []string // keys from the schema root down to the object schema
		typ    reflect.Type
		shared bool // the schema lives in chainkit/schema
	}{
		{"finding.schema.json", nil, reflect.TypeFor[Finding](), false},
		{"finding.schema.json", []string{"$defs", "target"}, reflect.TypeFor[Target](), false},
		{"finding.schema.json", []string{"$defs", "lines"}, reflect.TypeFor[Lines](), false},
		{"finding.schema.json", []string{"$defs", "sectionLines"}, reflect.TypeFor[SectionLines](), false},
		{"finding.schema.json", []string{"$defs", "position"}, reflect.TypeFor[Position](), false},
		{"finding.schema.json", []string{"$defs", "asset"}, reflect.TypeFor[Asset](), false},
		{"page.schema.json", nil, reflect.TypeFor[Page](), false},
		{"scope.schema.json", nil, reflect.TypeFor[ScopeRow](), false},
		{"config.schema.json", nil, reflect.TypeFor[Config](), false},
		{"evidence.schema.json", nil, reflect.TypeFor[Evidence](), false},
		{"problem.schema.json", nil, reflect.TypeFor[Problem](), true},
		{"report.schema.json", nil, reflect.TypeFor[Report](), false},
		{"report.schema.json", []string{"$defs", "section"}, reflect.TypeFor[Section](), false},
		{"location.schema.json", nil, reflect.TypeFor[Location](), false},
		{"version.schema.json", nil, reflect.TypeFor[VersionInfo](), true},
		{"command.schema.json", nil, reflect.TypeFor[Command](), true},
		{"command.schema.json", []string{"$defs", "description"}, reflect.TypeFor[Description](), true},
		{"command.schema.json", []string{"$defs", "requires"}, reflect.TypeFor[Requires](), true},
		{"command.schema.json", []string{"$defs", "range"}, reflect.TypeFor[Range](), true},
		{"command.schema.json", []string{"$defs", "schemas"}, reflect.TypeFor[Schemas](), true},
	}
	for _, tt := range tests {
		t.Run(tt.typ.Name(), func(t *testing.T) {
			obj := loadSchema(t, tt.file, tt.path, tt.shared)

			var props []string
			for name := range obj.Properties {
				props = append(props, name)
			}
			slices.Sort(props)
			slices.Sort(obj.Required)

			wantProps, wantRequired := jsonFields(tt.typ)
			if tt.typ == reflect.TypeFor[Requires]() {
				// The shared schema names the rejected legacy member so it can
				// forbid it; the Go type keeps it in Extra instead.
				props = slices.DeleteFunc(props, func(s string) bool { return s == "schema_version" })
			}
			if !slices.Equal(props, wantProps) {
				t.Errorf("schema properties = %v, Go fields = %v", props, wantProps)
			}
			// Emit always sets schema_version; the struct tags leave it out at
			// zero so a plain round trip doesn't invent one.
			wantRequired = slices.DeleteFunc(wantRequired, func(s string) bool { return s == "schema_version" })
			haveRequired := slices.DeleteFunc(slices.Clone(obj.Required), func(s string) bool { return s == "schema_version" })
			if !tt.shared && !slices.Equal(haveRequired, wantRequired) {
				t.Errorf("schema required = %v, Go non-omitzero fields = %v", obj.Required, wantRequired)
			}
			if !obj.AdditionalProperties {
				t.Error("additionalProperties must be true: records pass through unknown fields")
			}
		})
	}
}

type objectSchema struct {
	Properties           map[string]any `json:"properties"`
	Required             []string       `json:"required"`
	AdditionalProperties bool           `json:"additionalProperties"`
}

func loadSchema(t *testing.T, file string, path []string, shared bool) objectSchema {
	t.Helper()
	dir := "../schema/"
	if shared {
		dir = ""
		for _, d := range []string{"../../chainkit/schema/", "../../../../../chainkit/schema/"} {
			if _, err := os.Stat(d + file); err == nil {
				dir = d
				break
			}
		}
		if dir == "" {
			t.Skip("needs the chainkit repository's schema folder")
		}
	}
	b, err := os.ReadFile(dir + file)
	if errors.Is(err, fs.ErrNotExist) {
		t.Skip("needs the report repository's schema folder")
	}
	if err != nil {
		t.Fatal(err)
	}
	var node any
	if err := json.Unmarshal(b, &node); err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	for _, key := range path {
		m, ok := node.(map[string]any)
		if !ok {
			t.Fatalf("%s: %v is not an object", file, path)
		}
		node = m[key]
	}
	sub, err := json.Marshal(node)
	if err != nil {
		t.Fatal(err)
	}
	var obj objectSchema
	if err := json.Unmarshal(sub, &obj); err != nil {
		t.Fatalf("%s %v: %v", file, path, err)
	}
	return obj
}

// jsonFields returns the sorted JSON member names a struct declares, and the
// subset that is always encoded (no omitzero).
func jsonFields(typ reflect.Type) (all, required []string) {
	for f := range typ.Fields() {
		name, opts, _ := strings.Cut(f.Tag.Get("json"), ",")
		if f.Anonymous && name == "" {
			// A Go embedded struct is embedded in JSON too.
			a, r := jsonFields(f.Type)
			all, required = append(all, a...), append(required, r...)
			continue
		}
		if name == "" || opts == "embed" {
			continue
		}
		all = append(all, name)
		if !strings.Contains(opts, "omitzero") {
			required = append(required, name)
		}
	}
	slices.Sort(all)
	slices.Sort(required)
	return all, required
}
