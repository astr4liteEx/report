package sdk

import (
	"encoding/json/jsontext"

	"github.com/astr4liteEx/chainkit/record"
)

// The record kinds report reads and writes. A plugin's own kinds are
// x-<plugin>[-<name>].
const (
	KindFinding  = "finding"
	KindPage     = "page"
	KindScope    = "scope"
	KindConfig   = "config"
	KindEvidence = "evidence"
	KindProblem  = record.KindProblem
	KindReport   = "report"
	KindLocation = "location"
	KindCommand  = record.KindCommand
	KindVersion  = record.KindVersion
)

// The current version of each kind report's built-ins may newly produce.
// These constants are the one authoritative version table; the internal
// record types and every published schema `const` are checked against them.
const (
	SchemaVersionFinding  = 3
	SchemaVersionPage     = 3
	SchemaVersionScope    = 3
	SchemaVersionConfig   = 3
	SchemaVersionEvidence = 3
	SchemaVersionReport   = 3
	SchemaVersionLocation = 3
)

// FormatVersion is report's report format version, carried in `format`.
const FormatVersion = 2

// A Record is one of this package's record types: Emit sets its kind and
// current schema version.
type Record = record.Record

// The shared base record kinds live in chainkit, so report and every other
// tool write and read the same problem, command and version records.
type (
	Problem     = record.Problem
	Command     = record.Command
	VersionInfo = record.VersionInfo
	Level       = record.Level
)

const (
	Error   = record.Error
	Warning = record.Warning
)

func (Finding) RecordKind() string        { return KindFinding }
func (Page) RecordKind() string           { return KindPage }
func (ScopeRow) RecordKind() string       { return KindScope }
func (Config) RecordKind() string         { return KindConfig }
func (Evidence) RecordKind() string       { return KindEvidence }
func (Report) RecordKind() string         { return KindReport }
func (Location) RecordKind() string       { return KindLocation }
func (Finding) RecordSchemaVersion() int  { return SchemaVersionFinding }
func (Page) RecordSchemaVersion() int     { return SchemaVersionPage }
func (ScopeRow) RecordSchemaVersion() int { return SchemaVersionScope }
func (Config) RecordSchemaVersion() int   { return SchemaVersionConfig }
func (Evidence) RecordSchemaVersion() int { return SchemaVersionEvidence }
func (Report) RecordSchemaVersion() int   { return SchemaVersionReport }
func (Location) RecordSchemaVersion() int { return SchemaVersionLocation }

// Severity is a finding's severity level. The order of levels is set by
// the report's config, not by this type.
type Severity string

// The severity levels report knows by default.
const (
	Critical Severity = "critical"
	High     Severity = "high"
	Medium   Severity = "medium"
	Low      Severity = "low"
	Info     Severity = "info"
)

// Finding is a "finding" record: one finding, as report finding get, parser
// plugins and report assemble give it. In an assembled report each target
// carries its scope row, links to files in the report name them by
// absolute path, and Assets is set.
type Finding struct {
	Kind          string            `json:"kind"`
	SchemaVersion int               `json:"schema_version,omitzero"` // current version, set by Emit
	ID            string            `json:"id,omitzero"`
	Title         string            `json:"title"`
	Targets       []Target          `json:"targets"` // the scope rows it was found on
	Severity      Severity          `json:"severity"`
	Path          string            `json:"path,omitzero"` // relative to the report root
	Rev           string            `json:"rev,omitzero"`  // the file's revision; pass it back as --if-rev
	Sections      map[string]string `json:"sections,omitzero"`
	Evidence      []string          `json:"evidence,omitzero"` // relative to the finding file's folder
	Lines         *Lines            `json:"lines,omitzero"`    // set by --lines; report finding add ignores it
	// Assets are the files the finding lists and links, set by --assets
	// and by report assemble. report finding add reads each one's Ref and File:
	// it copies the file in and points Ref at the copy.
	Assets []Asset `json:"assets,omitzero"`

	// Extra holds every member not named above, so records pass through
	// with fields this version of report doesn't know.
	Extra map[string]jsontext.Value `json:",embed"`
}

// Target is one place a finding was found on, attributed to a scope row.
// Scope names the row's ID; Host is set only when the row is a range (a
// CIDR or *.domain) and says where inside it. Port and protocol are
// optional and must fit the row's.
//
// A parser plugin, which doesn't know the report's scope, sets Host (and
// Port and Protocol) and leaves Scope empty; report scope match fills Scope.
// report finding add refuses a target without Scope.
type Target struct {
	Scope    string    `json:"scope,omitzero"` // a scope row's ID
	Row      *ScopeRow `json:"row,omitzero"`   // the row itself, in an assembled report
	Host     string    `json:"host,omitzero"`
	Port     int       `json:"port,omitzero"`
	Protocol string    `json:"protocol,omitzero"` // "tcp" or "udp"

	Extra map[string]jsontext.Value `json:",embed"`
}

// Page is a "page" record: one page of report-level prose, such as an
// executive summary.
type Page struct {
	Kind          string   `json:"kind"`
	SchemaVersion int      `json:"schema_version,omitzero"` // current version, set by Emit
	ID            string   `json:"id"`
	Title         string   `json:"title"`
	Path          string   `json:"path,omitzero"` // relative to the report root
	Body          string   `json:"body"`          // markdown; ## headings in it are the page's own
	Evidence      []string `json:"evidence,omitzero"`
	Rev           string   `json:"rev,omitzero"`
	Lines         *Lines   `json:"lines,omitzero"`
	Assets        []Asset  `json:"assets,omitzero"` // as for Finding

	Extra map[string]jsontext.Value `json:",embed"`
}

// Lines is where a record's parts sit in its file, as --lines gives them:
// 1-based lines of the file as stored, so a checker can place a problem
// without parsing the file itself. Each record sets the members that
// apply to it.
type Lines struct {
	File     string                  `json:"file,omitzero"`     // the file's absolute path, symlinks kept
	Keys     map[string]Position     `json:"keys,omitzero"`     // frontmatter or report.yaml top-level keys
	Sections map[string]SectionLines `json:"sections,omitzero"` // a finding's, keyed like Finding.Sections
	Body     int                     `json:"body,omitzero"`     // the line a page's body starts on
	Row      int                     `json:"row,omitzero"`      // the line a scope row starts on

	Extra map[string]jsontext.Value `json:",embed"`
}

// SectionLines is where one section sits in a finding file. Line Text+n
// is line n+1 of the section's text in Finding.Sections.
type SectionLines struct {
	Heading int `json:"heading"`
	Text    int `json:"text,omitzero"` // the text's first line; absent when the section is empty

	Extra map[string]jsontext.Value `json:",embed"`
}

// Position is a place in a file: a 1-based line, and the 1-based byte in
// that line.
type Position struct {
	Line   int `json:"line"`
	Column int `json:"column"`

	Extra map[string]jsontext.Value `json:",embed"`
}

// Config is a "config" record: report.yaml as in effect, defaults filled in.
// Plugin sections (x-<plugin>) are in Extra; other keys report doesn't
// define are left out.
type Config struct {
	Kind             string            `json:"kind"`
	SchemaVersion    int               `json:"schema_version,omitzero"` // current version, set by Emit
	Format           int               `json:"format,omitzero"`
	Severities       []Severity        `json:"severities,omitzero"`        // most severe first
	Sections         map[string]string `json:"sections,omitzero"`          // fixed section key -> its heading
	RequiredSections []string          `json:"required_sections,omitzero"` // section keys, or a custom section's heading
	Rules            map[string]Level  `json:"rules,omitzero"`             // rule name -> the level its problems take
	// Pages orders the pages: page IDs, and "findings" where the findings
	// go. Pages it doesn't list come last, by ID.
	Pages         []string `json:"pages,omitzero"`
	RequiredPages []string `json:"required_pages,omitzero"` // pages that must exist with a body
	Rev           string   `json:"rev,omitzero"`
	Lines         *Lines   `json:"lines,omitzero"`

	// Extra holds the x-<plugin> sections and any unknown members.
	Extra map[string]jsontext.Value `json:",embed"`
}

// The sources of a reference to a file.
const (
	SourceFrontmatter = "frontmatter" // the evidence list
	SourceBody        = "body"        // a link in the text
)

// Asset is one file a finding or page lists in its evidence or links in
// its text.
type Asset struct {
	Ref    string `json:"ref,omitzero"`    // as the owner writes it, relative to its file
	Path   string `json:"path,omitzero"`   // relative to the report root; absent when Ref leaves the report
	File   string `json:"file,omitzero"`   // absolute, symlinks kept: the file to open or copy
	Source string `json:"source,omitzero"` // SourceFrontmatter or SourceBody
	// MediaType is the file's type, from its extension, else its content.
	MediaType string `json:"media_type,omitzero"`
	Text      string `json:"text,omitzero"`  // a link's text, its caption
	Image     bool   `json:"image,omitzero"` // the link is an image

	Extra map[string]jsontext.Value `json:",embed"`
}

// Evidence is an "evidence" record report evidence get emits: one reference
// a finding or page makes to a file, or with --orphans a file in an
// evidence folder nothing references (no owner, Ref or Source).
type Evidence struct {
	Kind          string `json:"kind"`
	SchemaVersion int    `json:"schema_version,omitzero"` // current version, set by Emit
	Finding       string `json:"finding,omitzero"`        // the owner, when a finding
	Page          string `json:"page,omitzero"`           // the owner, when a page
	Asset
	Exists  bool   `json:"exists"`
	Section string `json:"section,omitzero"` // the finding section a link is in
	Line    int    `json:"line,omitzero"`    // where the reference is in the owner's file
	Rev     string `json:"rev,omitzero"`     // the owner's rev
}

// ScopeRow is a "scope" record: one in-scope asset, a row of scope.csv.
type ScopeRow struct {
	Kind          string `json:"kind"`
	SchemaVersion int    `json:"schema_version,omitzero"` // current version, set by Emit
	ID            string `json:"id"`
	Host          string `json:"host"`
	Port          int    `json:"port,omitzero"`     // absent: every port
	Protocol      string `json:"protocol,omitzero"` // "tcp" or "udp"; absent: any
	// Rev is the row's revision, over the header and the row's own text.
	Rev   string `json:"rev,omitzero"`
	Lines *Lines `json:"lines,omitzero"`

	// Extra holds the row's other columns and any unknown members.
	Extra map[string]jsontext.Value `json:",embed"`
}

// Report is the "report" record report assemble emits: the whole
// render-ready report, so renderers only present it.
type Report struct {
	Kind          string     `json:"kind"`
	SchemaVersion int        `json:"schema_version"`
	Severities    []Severity `json:"severities"` // most severe first
	// Sections are the finding sections in the order report writes them: the
	// fixed ones with this report's headings, then the custom ones it
	// requires. A finding's sections are keyed by Key.
	Sections []Section `json:"sections"`
	// Order is the report's parts in reading order: page IDs, and
	// "findings" where the findings go.
	Order    []string         `json:"order"`
	Summary  map[Severity]int `json:"summary"` // finding count per level
	Scope    []ScopeRow       `json:"scope"`
	Findings []Finding        `json:"findings"` // by severity, then ID
	Pages    []Page           `json:"pages"`    // in Order

	Extra map[string]jsontext.Value `json:",embed"`
}

// Section is one finding section: the key a finding's sections use and
// the heading this report gives it.
type Section struct {
	Key     string `json:"key"`
	Heading string `json:"heading"`

	Extra map[string]jsontext.Value `json:",embed"`
}

// Location is a "location" record report ls emits: a report found. Format
// and Findings are nil when its config doesn't parse.
type Location struct {
	Kind          string `json:"kind"`
	SchemaVersion int    `json:"schema_version,omitzero"` // current version, set by Emit
	Path          string `json:"path"`                    // absolute
	Format        *int   `json:"format,omitzero"`
	Findings      *int   `json:"findings,omitzero"` // finding files that parse

	Extra map[string]jsontext.Value `json:",embed"`
}
