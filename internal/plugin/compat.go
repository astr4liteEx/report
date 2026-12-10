package plugin

import (
	"encoding/json/jsontext"
	"encoding/json/v2"

	"github.com/astr4liteEx/chainkit/extension"

	"github.com/astr4liteEx/report/sdk"
)

// Compatible checks an extension's raw requirements against report's version
// advertisement. It is unknown-compatible whenever either side contains a
// member the shared contract does not define.
func Compatible(requires *sdk.Requires, v sdk.VersionInfo) error {
	if requires == nil {
		return nil
	}
	raw, err := json.Marshal(requires, json.Deterministic(true))
	if err != nil {
		return err
	}
	adv, err := json.Marshal(v, json.Deterministic(true))
	if err != nil {
		return err
	}
	return extension.CheckCompatibility(jsontext.Value(raw), jsontext.Value(adv))
}

// Advertisement is the version record report publishes for compatibility
// checks.
func Advertisement(version string, versions map[string]int, format int) sdk.VersionInfo {
	return sdk.VersionInfo{Kind: "version", Version: version, SchemaVersions: versions, Format: format}
}
