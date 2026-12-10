package sdk

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/astr4liteEx/chainkit/record"
)

// Description is what a plugin prints for --describe: one JSON object on
// one line. report help shows it; the plugin's name comes from its file
// name (report-parse-nuclei is the command parse-nuclei), not from here. Every
// built-in answers --describe the same way.
type Description struct {
	Summary string `json:"summary"`          // one line: what the plugin does
	Usage   string `json:"usage,omitzero"`   // one line, e.g. "report parse-nuclei < results.jsonl"
	Version string `json:"version,omitzero"` // the plugin's own version

	// Input and Output name the data the plugin takes and gives: "records"
	// for an report JSON Lines stream, otherwise "<format>" or
	// "<format>/<tool>", such as "xml/nessus" or "pdf". Empty is "not said".
	Input  string `json:"input,omitzero"`
	Output string `json:"output,omitzero"`

	// Roles names what the plugin is, so a tool on top of report can find,
	// say, every checker: RoleSource, RoleFilter, RoleConverter,
	// RoleChecker, RoleSink or RoleRenderer. A plugin can hold several;
	// empty is "not said".
	Roles []string `json:"roles,omitzero"`

	// Reads and Emits name the record kinds the plugin depends on and
	// produces, for a tool that composes pipelines. Optional.
	Reads []string `json:"reads,omitzero"`
	Emits []string `json:"emits,omitzero"`

	// Schemas are JSON Schemas (draft 2020-12) for the x- names the plugin
	// owns, which report validate checks. Requires says which host output the
	// plugin works with.
	Schemas  *Schemas  `json:"schemas,omitzero"`
	Requires *Requires `json:"requires,omitzero"`

	// Extra holds any unknown members.
	Extra map[string]jsontext.Value `json:",embed"`
}

// RecordDescription converts the --describe answer to the shared command
// record's description, keeping unknown members and the schemas and
// requirements as their original JSON.
func (d Description) RecordDescription() (record.Description, error) {
	var rd record.Description
	b, err := json.Marshal(d, json.Deterministic(true))
	if err != nil {
		return rd, err
	}
	if err := json.Unmarshal(b, &rd); err != nil {
		return rd, err
	}
	return rd, nil
}

// Schemas are the JSON Schemas a plugin declares for what it owns, by
// noun. A plugin named <command> owns x-<command> (its config section)
// and the names starting x-<command>- (keys, columns and record kinds); a
// schema for any other name is ignored. A $ref may point inside the
// schema or at one of report's schemas by its $id, nowhere else.
type Schemas struct {
	// Finding, Page and Scope map each frontmatter key or scope column to
	// a schema for its value; a scope value is the CSV text.
	Finding map[string]jsontext.Value `json:"finding,omitzero"`
	Page    map[string]jsontext.Value `json:"page,omitzero"`
	Scope   map[string]jsontext.Value `json:"scope,omitzero"`
	// Config is the schema for the plugin's whole x-<command> section of
	// report.yaml.
	Config jsontext.Value `json:"config,omitzero"`
	// Kinds maps each x- record kind to a schema for the whole record.
	Kinds map[string]jsontext.Value `json:"kinds,omitzero"`

	// Extra holds any unknown members.
	Extra map[string]jsontext.Value `json:",embed"`
}

// Requires gives the host record kinds a plugin depends on, each as a
// range, and the report format for report. A kind left out is unconstrained;
// a range with both bounds open is "any version". An unknown requirement
// member makes compatibility unknown.
type Requires struct {
	SchemaVersions map[string]Range `json:"schema_versions,omitzero"`
	Format         *Range           `json:"format,omitzero"`

	// Extra holds any unknown members.
	Extra map[string]jsontext.Value `json:",embed"`
}

// A Range is the versions from Min to Max, both included. A bound left
// out (zero) is open, so {Min: 2} fits 2 and every later version.
type Range struct {
	Min int `json:"min,omitzero"`
	Max int `json:"max,omitzero"`

	// Extra holds any unknown members.
	Extra map[string]jsontext.Value `json:",embed"`
}

// Has reports whether v is in the range; a nil range has every version.
func (r *Range) Has(v int) bool {
	return r == nil || (r.Min == 0 || v >= r.Min) && (r.Max == 0 || v <= r.Max)
}

// String writes the range for people: "2", "2 to 3", "2 or later",
// "up to 1", or "any" for a nil or open range.
func (r *Range) String() string {
	switch {
	case r == nil || r.Min == 0 && r.Max == 0:
		return "any"
	case r.Max == 0:
		return strconv.Itoa(r.Min) + " or later"
	case r.Min == 0:
		return "up to " + strconv.Itoa(r.Max)
	case r.Min == r.Max:
		return strconv.Itoa(r.Min)
	}
	return strconv.Itoa(r.Min) + " to " + strconv.Itoa(r.Max)
}

// Fits reports whether a plugin requiring r works with an report advertising
// v. A missing advertised kind, an empty advertisement, or an unknown
// requirement member means compatibility is unknown, not version 1.
func (r *Requires) Fits(v VersionInfo) bool {
	if r == nil {
		return true
	}
	if len(r.Extra) > 0 {
		return false
	}
	for kind, want := range r.SchemaVersions {
		if len(want.Extra) > 0 {
			return false
		}
		got, ok := v.SchemaVersions[kind]
		if !ok || !want.Has(got) {
			return false
		}
	}
	if r.Format != nil && (len(r.Format.Extra) > 0 || v.Format == 0 || !r.Format.Has(v.Format)) {
		return false
	}
	return true
}

// The roles a plugin can declare in Description.Roles. Each is a promise
// the protocol's --describe section spells out.
const (
	// RoleSource produces records from some other input.
	RoleSource = "source"
	// RoleFilter reads records on stdin and writes records on stdout.
	RoleFilter = "filter"
	// RoleConverter reads records and writes records of another kind.
	RoleConverter = "converter"
	// RoleChecker emits problem records about the report, exits 1 only
	// when one is an error, and never changes the report.
	RoleChecker = "checker"
	// RoleSink changes the report, only through $REPORT_BIN write commands.
	RoleSink = "sink"
	// RoleRenderer reads a report record and writes a document to a place
	// it's given (a file or folder flag); it never changes the report and
	// writes no records to stdout.
	RoleRenderer = "renderer"
)

// The two sources a command record names.
const (
	SourceBuiltin   = "builtin"
	SourceExtension = "extension"
)

// Plugin is a plugin program: its description and the function that does
// its work. Run gets the arguments after the command and its streams, and
// returns the exit code: 0 success, 1 problems in the input, 2 usage.
type Plugin struct {
	Description
	Run func(args []string, stdin io.Reader, stdout, stderr io.Writer) int
	// Complete, if set, gives the candidates for the word being typed,
	// toComplete, after args: each "value" or "value\tdescription". Unset,
	// the shell completes file names.
	Complete func(args []string, toComplete string) []string
}

// Shell completion directives, as cobra's __complete protocol ends its
// answer with ":<directive>".
const (
	completeDefault = 0 // the shell may fall back to file names
	completeNoFiles = 4 // only the candidates given
)

// Run runs a plugin. It answers these itself, doing no work:
//   - a lone --describe: the description, one JSON line;
//   - a lone --help or -h: the usage and summary;
//   - __complete <args...> <word>: shell completion, from p.Complete.
//
// Anything else goes to p.Run. It never exits and never touches os.Stdin,
// os.Stdout or os.Stderr, so plugin tests call it directly.
func Run(p Plugin, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		if p.Usage != "" {
			fmt.Fprintf(stdout, "Usage: %s\n\n", p.Usage)
		}
		fmt.Fprintln(stdout, p.Summary)
		return 0
	}
	if len(args) > 0 && (args[0] == "__complete" || args[0] == "__completeNoDesc") {
		rest := args[1:]
		word := ""
		if len(rest) > 0 {
			rest, word = rest[:len(rest)-1], rest[len(rest)-1]
		}
		directive := completeDefault
		if p.Complete != nil {
			for _, c := range p.Complete(rest, word) {
				if args[0] == "__completeNoDesc" {
					c, _, _ = strings.Cut(c, "\t")
				}
				fmt.Fprintln(stdout, c)
			}
			directive = completeNoFiles
		}
		fmt.Fprintf(stdout, ":%d\n", directive)
		return 0
	}
	if len(args) == 1 && args[0] == "--describe" {
		if err := json.MarshalWrite(stdout, p.Description, json.Deterministic(true)); err != nil {
			fmt.Fprintln(stderr, "describe:", err)
			return 1
		}
		if _, err := io.WriteString(stdout, "\n"); err != nil {
			return 1
		}
		return 0
	}
	return p.Run(args, stdin, stdout, stderr)
}

// Main is the whole of a plugin's main function:
//
//	func main() { sdk.Main(plugin) }
//
// It calls Run with the process's arguments and streams and exits with the
// code it returns. Exiting skips anything deferred in the plugin's main, so
// put cleanup in Plugin.Run, whose defers always run first.
func Main(p Plugin) {
	os.Exit(Run(p, os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// Bin is the report to call back into, such as `Bin() finding get --json`:
// $REPORT_BIN when report started the plugin, so it gets the same report version,
// otherwise "report" from PATH. A plugin never requires being started by report.
func Bin() string {
	if b := os.Getenv("REPORT_BIN"); b != "" {
		return b
	}
	return "report"
}
