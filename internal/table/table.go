// Package table owns report's six-column inventory table layout. The rows are
// neutral inventory summaries; report chooses the section, the column order
// and how a cell is written. knowledgebase's former `table` emit stays a
// compatibility shim until its output is byte-identical to this layout.
package table

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

const (
	// Section is the report section the six-column table occupies.
	Section = "Outdated and unsupported"
	// Member is the neutral row member a producing emit adds to a finding
	// record, and this package renders into Section.
	Member = "x-table"
	// SchemaVersion versions Member. Version 1 is the only one this
	// package reads.
	SchemaVersion = 1
)

// A Column is one table column: its heading and how it reads a neutral row.
type Column struct {
	Header string
	Cell   func(map[string]any) (string, error)
}

// A Layout is the table's declarative spec: one section name, the columns in
// order, and the fallbacks each cell applies. Render uses it as data.
type Layout struct {
	Section string
	Columns []Column
}

// SixColumn is report's layout for the inventory summary table.
func SixColumn() Layout {
	return Layout{Section: Section, Columns: []Column{
		{Header: "Software", Cell: softwareCell},
		{Header: "Version", Cell: versionCell},
		{Header: "CVEs", Cell: cvesCell},
		{Header: "Unsupported", Cell: unsupportedCell},
		{Header: "EoL Date", Cell: eolCell},
		{Header: "Affected assets", Cell: assetsCell},
	}}
}

// Render writes the Markdown section for rows and returns the finding targets
// the rows name. It refuses the whole table for a row that is not an object or
// a member whose type the layout cannot read; it never writes a partial table.
func (l Layout) Render(rows []any) (string, []map[string]any, error) {
	var b strings.Builder
	headers := make([]string, len(l.Columns))
	separators := make([]string, len(l.Columns))
	for i, c := range l.Columns {
		headers[i] = c.Header
		separators[i] = "---"
	}
	fmt.Fprintf(&b, "| %s |\n| %s |", strings.Join(headers, " | "), strings.Join(separators, " | "))

	var targets []map[string]any
	seenTargets := map[string]bool{}
	for i, raw := range rows {
		row, ok := raw.(map[string]any)
		if !ok {
			return "", nil, fmt.Errorf("row %d is %T, want an object", i+1, raw)
		}
		cells := make([]string, len(l.Columns))
		for j, c := range l.Columns {
			cell, err := c.Cell(row)
			if err != nil {
				return "", nil, fmt.Errorf("row %d, %s: %w", i+1, c.Header, err)
			}
			cells[j] = escape(cell)
		}
		fmt.Fprintf(&b, "\n| %s |", strings.Join(cells, " | "))
		rowOut, err := rowTargets(row)
		if err != nil {
			return "", nil, fmt.Errorf("row %d: %w", i+1, err)
		}
		for _, target := range rowOut {
			key := fmt.Sprintf("%v|%v|%v", target["host"], target["port"], target["protocol"])
			if seenTargets[key] {
				continue
			}
			seenTargets[key] = true
			targets = append(targets, target)
		}
	}
	return b.String(), targets, nil
}

func escape(s string) string { return strings.ReplaceAll(s, "|", `\|`) }

func softwareCell(row map[string]any) (string, error) {
	return orDash(firstString(row, "product", "software", "name")), nil
}

func versionCell(row map[string]any) (string, error) {
	return orDash(firstString(row, "version")), nil
}

func unsupportedCell(row map[string]any) (string, error) {
	switch fmt.Sprint(row["unsupported"]) {
	case "yes", "true":
		return "Yes", nil
	case "no", "false":
		return "No", nil
	case "unless-extended":
		return "Yes, unless extended", nil
	case "unknown":
		return "Unknown", nil
	default:
		return "Unknown", nil
	}
}

func eolCell(row map[string]any) (string, error) {
	if support, ok := row["support"].(map[string]any); ok {
		if s := firstString(support, "ends", "extended_ends"); s != "" {
			return s, nil
		}
	}
	return orDash(firstString(row, "eol", "eol_date", "ends", "support_end")), nil
}

func assetsCell(row map[string]any) (string, error) {
	list, err := tableList(row)
	if err != nil {
		return "", err
	}
	seen := map[string]bool{}
	var assets []string
	for _, item := range list {
		host := targetHost(item)
		if host == "" || seen[host] {
			continue
		}
		seen[host] = true
		assets = append(assets, host)
	}
	if len(assets) == 0 {
		return "—", nil
	}
	return strings.Join(assets, ", "), nil
}

func cvesCell(row map[string]any) (string, error) {
	value, ok := row["cves"]
	if !ok || value == nil {
		return "None", nil
	}
	var total any
	var known []string
	list := value
	if m, ok := value.(map[string]any); ok {
		total = m["total"]
		known = stringList(m["known_exploited"])
		switch {
		case nonEmpty(m["top"]):
			list = m["top"]
		case nonEmpty(m["ids"]):
			list = m["ids"]
		case nonEmpty(m["id"]):
			list = m["id"]
		default:
			list = nil
		}
	}
	text, err := cveIDs(list)
	if err != nil {
		return "", err
	}
	result := ""
	if n, ok := numberOf(total); ok && n != 0 {
		result = fmt.Sprintf("%v total", total)
	}
	if text != "" {
		if result != "" {
			result += ": "
		}
		result += text
	}
	if len(known) > 0 {
		if result != "" {
			result += "; "
		}
		result += "known exploited: " + strings.Join(known, ", ")
	}
	if m, ok := value.(map[string]any); ok && result == "" {
		if id := firstString(m, "id"); id != "" {
			result = id
		} else if e := firstString(m, "error"); e != "" {
			result = "Unknown"
		}
	}
	if result == "" {
		return "None", nil
	}
	return result, nil
}

func cveIDs(list any) (string, error) {
	switch v := list.(type) {
	case nil:
		return "", nil
	case string:
		return v, nil
	case []any:
		var ids []string
		for _, item := range v {
			if m, ok := item.(map[string]any); ok {
				if id := firstString(m, "id"); id != "" {
					ids = append(ids, id)
				}
				continue
			}
			if item != nil {
				ids = append(ids, fmt.Sprintf("%v", item))
			}
		}
		return strings.Join(ids, ", "), nil
	default:
		return "", fmt.Errorf("cves list is %T, want an array or string", list)
	}
}

// tableList is the target list a row names: targets, then assets, then
// affected_assets. It must be an array when present.
func tableList(row map[string]any) ([]any, error) {
	for _, name := range []string{"targets", "assets", "affected_assets"} {
		value, ok := row[name]
		if !ok || !nonEmpty(value) {
			continue
		}
		list, ok := value.([]any)
		if !ok {
			return nil, fmt.Errorf("%s is %T, want an array", name, value)
		}
		return list, nil
	}
	return nil, nil
}

// rowTargets is every target a row names, deduplicated by host, port and
// protocol.
func rowTargets(row map[string]any) ([]map[string]any, error) {
	list, err := tableList(row)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []map[string]any
	for _, item := range list {
		host := targetHost(item)
		if host == "" {
			continue
		}
		port, protocol, err := targetEndpoint(item)
		if err != nil {
			return nil, err
		}
		key := fmt.Sprintf("%v|%v|%v", host, port, protocol)
		if seen[key] {
			continue
		}
		seen[key] = true
		target := map[string]any{"host": host}
		if port != nil {
			target["port"] = port
		}
		if protocol != "" {
			target["protocol"] = protocol
		}
		out = append(out, target)
	}
	return out, nil
}

func targetHost(item any) string {
	switch v := item.(type) {
	case string:
		return v
	case map[string]any:
		if host := firstString(v, "hostname", "host", "fqdn", "name", "ip", "address"); host != "" {
			return host
		}
		if ips, ok := v["ips"].([]any); ok && len(ips) > 0 && ips[0] != nil {
			return fmt.Sprintf("%v", ips[0])
		}
		return firstString(v, "asset_id", "id")
	default:
		return ""
	}
}

// targetEndpoint reads a target's port and protocol. A zero port is absent,
// as the former emit treated it, and only tcp and udp are protocols.
func targetEndpoint(item any) (any, string, error) {
	row, ok := item.(map[string]any)
	if !ok {
		return nil, "", nil
	}
	port := row["port"]
	switch v := port.(type) {
	case nil:
		port = nil
	case string:
		if v == "" {
			port = nil
		} else if n, err := strconv.ParseFloat(v, 64); err == nil {
			port = n
		} else {
			return nil, "", fmt.Errorf("target port %q is not a number", v)
		}
	default:
		n, ok := numberOf(v)
		if !ok {
			return nil, "", fmt.Errorf("target port is %T, want a number", v)
		}
		if n == 0 {
			port = nil
		}
	}
	protocol := firstString(row, "protocol")
	if protocol != "tcp" && protocol != "udp" {
		protocol = ""
	}
	if port == nil && protocol == "" {
		return nil, "", nil
	}
	return port, protocol, nil
}

// nonEmpty mirrors the template's `if not` test for the values a row can
// carry: nil, an empty string/list/map and zero are absent.
func nonEmpty(value any) bool {
	switch v := value.(type) {
	case nil:
		return false
	case string:
		return v != ""
	case []any:
		return len(v) > 0
	case map[string]any:
		return len(v) > 0
	case bool:
		return v
	case json.Number:
		n, err := v.Float64()
		return err == nil && n != 0
	case float64:
		return v != 0
	case float32:
		return v != 0
	case int:
		return v != 0
	case int64:
		return v != 0
	default:
		return true
	}
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

func firstString(m map[string]any, names ...string) string {
	for _, name := range names {
		if v, ok := m[name]; ok && v != nil {
			if s, ok := v.(string); ok && s != "" {
				return s
			}
		}
	}
	return ""
}

func stringList(value any) []string {
	list, ok := value.([]any)
	if !ok {
		return nil
	}
	var out []string
	for _, item := range list {
		if s, ok := item.(string); ok && s != "" {
			out = append(out, s)
		}
	}
	return out
}

func numberOf(value any) (float64, bool) {
	switch v := value.(type) {
	case float64:
		return v, true
	case float32:
		return float64(v), true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case json.Number:
		n, err := v.Float64()
		return n, err == nil
	default:
		return 0, false
	}
}

// Apply renders the neutral Member object of a finding record. It accepts
// {"schema_version":1,"rows":[...]} and returns the section text and targets.
func (l Layout) Apply(value any) (string, []map[string]any, error) {
	m, ok := value.(map[string]any)
	if !ok {
		return "", nil, fmt.Errorf("%s is %T, want an object", Member, value)
	}
	version, ok := numberOf(m["schema_version"])
	if !ok || version != SchemaVersion {
		return "", nil, fmt.Errorf("%s schema_version is %v, want %d", Member, m["schema_version"], SchemaVersion)
	}
	rows, ok := m["rows"].([]any)
	if !ok {
		if m["rows"] == nil {
			rows = []any{}
		} else {
			return "", nil, fmt.Errorf("%s rows is %T, want an array", Member, m["rows"])
		}
	}
	return l.Render(rows)
}

// Equal reports whether two layouts have the same section and column order,
// so a caller can check the spec without comparing function values.
func (l Layout) Equal(other Layout) bool {
	if l.Section != other.Section || len(l.Columns) != len(other.Columns) {
		return false
	}
	for i := range l.Columns {
		if l.Columns[i].Header != other.Columns[i].Header {
			return false
		}
	}
	return true
}
