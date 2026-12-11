package main

import (
	"encoding/json/v2"
	"errors"

	"github.com/spf13/cobra"

	"github.com/astr4liteEx/report/internal/report"
	"github.com/astr4liteEx/report/internal/table"
	"github.com/astr4liteEx/report/sdk"
)

// findingTableCommand renders the six-column table section from the neutral
// rows a producing emit puts in x-table, and passes other records through.
func (e *env) findingTableCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "table",
		Short: "Render the six-column inventory table from a finding's neutral rows",
		Example: "  knowledgebase match --type report-finding --emit table-rows |\n" +
			"  report finding table | report scope match | report finding add",
		Annotations: io_("records", "records"),
		Args:        cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			return e.findingTable()
		},
	}
}

// findingTable is a converter: it reads finding records with x-table, writes
// the section and targets report owns, and passes every other record on. A
// row it cannot read fails that finding as a whole, never a partial table;
// the records before and after it stay in the stream.
func (e *env) findingTable() error {
	layout := table.SixColumn()
	failed := false
	var ps []report.Problem
	for rec, err := range sdk.Records(e.stdin) {
		var le *sdk.LineError
		switch {
		case errors.As(err, &le):
			failed = true
			if err := e.problem(report.Problem{Path: report.StreamPath, Line: le.Line, Rule: ruleInput, Level: report.Error, Message: le.Err.Error()}); err != nil {
				return err
			}
			continue
		case err != nil:
			return err
		}
		if rec.Kind == "problem" {
			if e.out.Table() {
				var p sdk.Problem
				if json.Unmarshal(rec.Raw, &p) == nil {
					if err := e.problem(report.Problem{Path: p.Path, Line: p.Line, Rule: p.Rule, Level: string(p.Level), Message: p.Message}); err != nil {
						return err
					}
				}
			} else if err := e.out.WriteRaw(rec.Raw); err != nil {
				return err
			}
			continue
		}
		if rec.Kind != sdk.KindFinding {
			if err := e.out.WriteRaw(rec.Raw); err != nil {
				return err
			}
			continue
		}
		if p := versionProblem(rec); p != nil {
			ps = append(ps, *p)
			failed = true
			continue
		}
		var finding map[string]any
		if err := json.Unmarshal(rec.Raw, &finding); err != nil {
			ps = append(ps, report.Problem{Path: report.StreamPath, Line: rec.Line, Rule: ruleInput, Level: report.Error, Message: "finding: " + err.Error()})
			continue
		}
		neutral, ok := finding[table.Member]
		if !ok {
			if err := e.out.WriteRaw(rec.Raw); err != nil {
				return err
			}
			continue
		}
		text, targets, err := layout.Apply(neutral)
		if err != nil {
			ps = append(ps, report.Problem{Path: report.StreamPath, Line: rec.Line, Rule: "table", Level: report.Error, Message: err.Error()})
			continue
		}
		sections, ok := finding["sections"].(map[string]any)
		if finding["sections"] == nil {
			sections = map[string]any{}
			finding["sections"] = sections
		} else if !ok {
			ps = append(ps, report.Problem{Path: report.StreamPath, Line: rec.Line, Rule: "table", Level: report.Error, Message: "finding sections is not an object"})
			continue
		}
		sections[layout.Section] = text
		delete(finding, table.Member)
		if targets == nil {
			targets = []map[string]any{}
		}
		finding["targets"] = targets
		if err := e.out.Write(finding); err != nil {
			return err
		}
	}
	if err := e.problems(ps); err != nil {
		return err
	}
	if failed {
		return errReported
	}
	return nil
}
