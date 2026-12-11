// Package plugin is report's adapter over the shared extension host. It
// finds and describes report-<name> executables through chainkit/extension,
// and adds report's own environment, table and schema rules.
package plugin

import (
	"path/filepath"
	"strings"

	"github.com/astr4liteEx/chainkit/extension"
)

// A Plugin is a report-<name> executable. It is the shared extension type.
type Plugin = extension.Extension

// ValidName reports whether name can name a plugin.
func ValidName(name string) bool { return extension.ValidName(name) }

// ErrNotFound is a plugin name with no report-<name> on PATH.
var ErrNotFound = extension.ErrNotFound

// Discover lists the plugins on pathList, sorted by name. The first of a name
// in PATH order wins, as in a shell. Empty and relative PATH entries are
// skipped; a .exe suffix names the same plugin.
func Discover(pathList string) []Plugin {
	ps, _ := extension.Discover("report", pathList)
	return ps
}

// Lookup finds one plugin on pathList.
func Lookup(pathList, name string) (Plugin, error) {
	return extension.Lookup("report", pathList, name)
}

// Env is environ with what plugins may read set: REPORT_BIN (self, so a
// plugin calls back into the same report) and, when reportDir isn't empty,
// REPORT_REPORT_DIR. Versions are advertised by `report version --json`, not a
// legacy tool-wide environment variable.
func Env(environ []string, reportDir, self string) []string {
	set := map[string]string{"REPORT_BIN": self}
	if reportDir != "" {
		if abs, err := filepath.Abs(reportDir); err == nil {
			set["REPORT_REPORT_DIR"] = abs
		}
	}
	var out []string
	for _, kv := range environ {
		k, _, _ := strings.Cut(kv, "=")
		if k != "REPORT_BIN" && k != "REPORT_SCHEMA_VERSION" && k != "REPORT_REPORT_DIR" {
			out = append(out, kv)
		}
	}
	for _, k := range []string{"REPORT_BIN", "REPORT_REPORT_DIR"} {
		if v := set[k]; v != "" {
			out = append(out, k+"="+v)
		}
	}
	return out
}
