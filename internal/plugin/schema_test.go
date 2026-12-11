package plugin

import (
	"encoding/json/jsontext"
	"testing"
)

// S18/N10: rpt/ is canonical, and the old report/ spelling in earlier docs
// still resolves to the same schema resource.
func TestCompileResolvesCanonicalAndHistoricalSchemaIDs(t *testing.T) {
	for _, url := range []string{
		"https://github.com/astr4liteEx/rpt/schema/scope.schema.json",
		"https://github.com/astr4liteEx/report/schema/scope.schema.json",
	} {
		t.Run(url, func(t *testing.T) {
			doc := jsontext.Value(`{"type":"object","properties":{"scope":{"$ref":"` + url + `"}},"required":["scope"]}`)
			sch, err := Compile("api", "finding", "x-api", doc)
			if err != nil {
				t.Fatalf("Compile: %v", err)
			}
			fails, err := Validate(sch, []byte(`{"scope":{"kind":"scope","schema_version":3,"id":"S-001","host":"web.example.test","port":443,"protocol":"tcp"}}`))
			if err != nil {
				t.Fatalf("Validate: %v", err)
			}
			if len(fails) != 0 {
				t.Fatalf("valid scope failed: %v", fails)
			}
		})
	}
}
