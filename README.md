<div align="center">

# report

**A small report engine for penetration-testing deliverables**

[![CI](https://github.com/astr4liteEx/report/actions/workflows/ci.yml/badge.svg)](https://github.com/astr4liteEx/report/actions/workflows/ci.yml)
![Go 1.27](https://img.shields.io/badge/go-1.27-00ADD8?logo=go&logoColor=white)
![Linux amd64/arm64](https://img.shields.io/badge/platform-linux%20amd64%20%7C%20arm64-lightgrey)
[![License: MIT](https://img.shields.io/badge/license-MIT-yellow.svg)](LICENSE)

[Overview](#overview) • [Install](#install) • [Quick start](#quick-start) • [Commands](#commands) • [Input and output](#input-and-output) • [Extensions](#extensions) • [Settings](#settings) • [Exit codes](#exit-codes) • [Recipes](#recipes) • [Development](#development) • [License](#license)

</div>

## Overview

In report, a report is a plain folder that holds markdown findings and pages, a scope table and a small YAML config. report defines that format, checks it, and sends it to other programs as JSON Lines. Everything else is a **plugin**, such as importing scanner output, scoring or rendering a PDF. A plugin is a separate program, in any language, that also runs on its own.

```
acme-external/
├── report.yaml              format version, severity levels, sections
├── scope.csv             the agreed scope: hosts, ranges, wildcard domains
├── findings/
│   ├── F-001-reflected-xss-in-search.md
│   ├── F-003-sql-injection-in-login.md
│   └── evidence/
│       └── F-003-login.png
└── pages/                report-level prose: executive summary, methodology
    └── P-001-executive-summary.md
```

- **Plain files.** Findings are markdown with YAML frontmatter. You can edit them in any editor, diff them and review them.
- **Format checking.** `report validate` finds missing sections, unknown severities, findings not attributed to a scope row (or to one that isn't in `scope.csv`), missing evidence files and more. It reports each problem with its file and line.
- **Unix pipelines.** Each command prints a table in a terminal and JSON Lines in a pipe, so you can chain parsers, filters and renderers.
- **No hidden state.** report never runs git, keeps nothing outside the report folder, and never needs a network.

> [!NOTE]
> A report holds the findings, not the engagement. The client name, test dates and title belong to whatever manages the project, and you pass them to the renderer.

## Install

This release is `v0.3.0`. **From a release archive:** download `report_0.3.0_linux_amd64.tar.gz` (or `report_0.3.0_linux_arm64.tar.gz`) and `SHA256SUMS`, check the checksum, extract the archive and run its installer:

```sh
sha256sum --check --ignore-missing SHA256SUMS
tar xzf report_0.3.0_linux_amd64.tar.gz
sh report_0.3.0_linux_amd64/install.sh --bin-dir ~/.local/bin
```

The archives are reproducible: building the same commit with `scripts/release.sh` gives the same bytes.

**From a checkout** (Go 1.27): build this checkout and the sibling `sdk/` workspace. `scripts/install.sh` installs `report` into `~/.local/bin`, `$PREFIX/bin`, or a folder you pass:

```sh
scripts/install.sh
```

`scripts/release.sh --snapshot` builds the same local Linux archives without a tag or publication.

Part of the [suite](https://github.com/astr4liteEx/suite); once the first release is published, install it with `suite install report`.

> [!IMPORTANT]
> report is developed and tested on Linux, and releases are Linux only.

**Shell completion:** Tab completes commands, actions, flags, IDs with their titles or hosts, severity levels, config keys and evidence references, read fresh from the report each time; a plugin completes its own arguments. Load the script for your shell:

```sh
source <(report completion bash)                                  # in ~/.bashrc
report completion zsh > "${fpath[1]}/_report"                        # zsh
report completion fish > ~/.config/fish/completions/report.fish      # fish
report completion powershell | Out-String | Invoke-Expression     # PowerShell profile
```

In nushell, run `generate completions report`: nushell's own command builds a completer that calls report.

## Quick start

`report new` creates an empty report. Add scope rows with `report scope add`, pipe finding records into `report finding add`, and `report validate` checks the result:

![report new creates a report, report scope add adds two scope rows, report finding add imports three findings, each shown in a bordered table, and report validate reports it clean](docs/demo/quick-start.gif)

When something is wrong, `report validate` names the file, the line and the rule. Here a finding cites a scope row that doesn't exist; `report finding set` fixes that one line, and `report finding get` shows the finding for reading:

![report validate reports S-99 missing from scope.csv, pointing at the line, report finding set points F-002's target at S-14, report validate passes, and report finding get F-002 shows the finding between rules](docs/demo/validate.gif)

To try it yourself, starting from one blank finding and filling it in:

```sh
report new acme-external         # report.yaml, an empty scope.csv and findings/
cd acme-external

report scope add --host 10.0.0.5 --port 443 --protocol tcp            # row S-001
report finding add --title "SQL injection in login" --severity high --target S-001

report validate                  # F-001's Description, Remediation and Proof of concept are empty
$EDITOR findings/F-001-sql-injection-in-login.md
report evidence add F-001 ~/shots/login-bypass.png --link poc --text "Login bypass"   # copied in, listed, linked
report validate                  # clean, exits 0

report assemble | report-render-pdf --client Acme --out report.pdf
```

For a filled-in example, see [`testdata/fixture`](testdata/fixture); it contains one planted problem for `report validate` to find.

`report-render-pdf` stands for any renderer plugin. `report assemble` prints one `report` record first, then zero or more warning `problem` records for the findings, pages, scope rows or config it could not use. The stream is total: broken input leaves the report incomplete, named in those warnings, rather than failing, and the exit code stays 0. The `report` record has each finding's and page's file and every file it lists or links (its `assets`, links pointed at their absolute paths), a count of findings per severity, and the report's section headings. A renderer reads every record, takes the one `report` record wherever it sits in the stream, and never treats a warning as the report record; it writes its document where `--out` says, so stdout carries only records. `report assemble --check` runs `report validate`'s rules first: any error-level problem means no report record, only those problems and exit 1, while warnings still produce the default stream, with a summary of what a renderer would get on stderr.

## Commands

| Command | What it does |
| --- | --- |
| `report new <dir>` | Creates an empty report in a new or empty folder and prints its `location` record. `--like <report>` takes another report's `report.yaml` and `scope.csv` columns, and `--with-pages` its pages too, IDs and evidence kept, for a house setup with boilerplate methodology. |
| `report ls [dir]` | Lists the reports at or under a folder (default: the current one), with each one's finding count. |
| `report ls --current` | Prints the report every other command would act on from here, found from `--report`, `$REPORT_REPORT_DIR` or the current folder. Exits 1 when there is none. |
| `report finding get [id...]` | Prints every finding, or those with the IDs given. `--lines` adds each finding file's absolute path and where each frontmatter key (`lines.keys`: line and column) and section sits in it, for checkers that load files or report problems by position. `--assets` adds every file the finding lists or links, so `report finding get --assets F-003 \| jq 'del(.id)' \| report finding add --report ../other` copies it to another report, evidence and all. |
| `report finding add` | Writes each finding record on stdin as a new finding file. With `--title` and `--severity` (and `--target`, `--id`), writes one blank finding with an empty heading for each required section. A `--target` is a scope ID (`S-14`) or a map (`'{scope: S-20, port: 22}'`). A severity that isn't one of the report's or a target protocol other than `tcp` or `udp` is refused. |
| `report finding set <id> <path> <value>...` | Changes one value, given as YAML. The path is a frontmatter key, `sections.<key>` (the text from stdin when no value is given, adding the section if it's missing) or `x-<plugin>.<key>`. Several values make a list: `targets S-12 '{scope: S-20, port: 443}'`. Setting `id` renames the finding, and its file when the name starts with the old ID. Only the lines that change are rewritten. |
| `report finding unset <id> <path>...` | Removes frontmatter keys, sections and plugin keys. A finding's `id`, `title` and `severity` can't be removed. |
| `report finding remove <id>...` | Removes findings, after asking on a terminal; elsewhere pass `--yes`. Their evidence files stay. |
| `report finding table` | Report's six-column inventory table layout. Reads finding records carrying neutral rows in `x-table`, writes the Markdown section **Outdated and unsupported** and its targets, and passes other records on. It never writes a partial table: a row it cannot read is a `table` problem and that finding is left out. See [the table layout](docs/table-layout.md). |
| `report page get [id...]` | Prints the report's pages of prose, such as an executive summary. `--lines` adds where each page's parts sit in its file; `--assets` is as for findings. |
| `report page add` | Writes each page record on stdin as a new page file, or one empty page from `--title` (and `--id`). |
| `report page set <id> <path> <value>...` | Changes a page's `title`, `evidence`, `body` (from stdin when no value is given) or another key. Setting `id` rewrites `pages` and `required_pages` in `report.yaml` too. |
| `report page unset <id> <path>...` | Removes keys from a page; `body` empties it. |
| `report page remove <id>...` | Removes pages, after asking on a terminal; elsewhere pass `--yes`. A page `report.yaml` lists is refused unless you pass `--force` (leave the entry) or `--cleanup` (drop it). |
| `report scope get [id...]` | Prints scope rows, or only those with the IDs given. `--lines` adds the line of `scope.csv` each row starts on. |
| `report scope add` | Appends each scope record on stdin to `scope.csv`, or one row from `--host` (and `--port`, `--protocol`, `--id`, `--col name=value`). A row without an ID gets the next free `S-NNN`, counting the IDs findings cite as well as the rows. |
| `report scope set <id> <column> <value>` | Changes one cell of a row. Setting `id` renames the row and every finding target citing it. A change that leaves a citing target unfit (a new port, say) is refused unless you pass `--force` (leave it) or `--cleanup` (drop it). |
| `report scope unset <id> <column>...` | Blanks cells of a row. A row's `id` and `host` can't be blanked. |
| `report scope remove <id>...` | Removes scope rows, after asking on a terminal; elsewhere pass `--yes`. A row a finding cites is refused unless you pass `--force` (leave the targets dangling) or `--cleanup` (drop them). |
| `report scope match` | Reads finding records on stdin and attributes each target that has a `host` and no scope ID to the most specific scope row covering it. `--drop-out-of-scope` drops targets no row covers, and findings left with none. |
| `report evidence get [owner...]` | Lists every evidence file the findings and pages list or link to, with its path, media type and whether it exists; a link also gives its text, section, line and column. `--orphans` adds the files in `findings/evidence/` and `pages/evidence/` that nothing references. |
| `report evidence add <owner> <file>...` | Lists files in a finding's or page's evidence. A file already in the report is listed where it is; others are copied into `findings/evidence/` or `pages/evidence/` as `<id>-<name>.<ext>` (`--as <name>` names a single copy). `--link <section> --text <caption>` also links each file at the end of that section (`body` for a page), as an image when it is one. With no files, reads `evidence` records naming the owner and `file`. |
| `report evidence set <owner> <ref> caption\|path <value>` | `caption` rewrites the text of every link to the file, and is refused when nothing links it. `path` moves the file and rewrites every reference to it, in every finding and page. `report evidence unset <owner> <ref> caption` empties the caption. |
| `report evidence remove <owner> <ref>` | Detaches a file: its evidence list entry and image links go, and text links keep their words unless `--drop-text`. The file stays for `prune`. Asks on a terminal; elsewhere pass `--yes`. |
| `report evidence prune` | Removes the files in `findings/evidence/` and `pages/evidence/` that nothing references, after asking on a terminal; elsewhere pass `--yes`. `--dry-run` only lists them. |
| `report config get [path]` | Prints the report config as one record: severities, section headings, required sections, rule levels and plugin settings, defaults filled in. A path gives only that member; `--merged x-<plugin>` lays a plugin's report section over its user settings file. |
| `report config set <path> <value>...` | Changes one config value. `--rename old=new` with a new `severities` or `required_sections` list rewrites every finding using the old name; dropping a level findings still use needs `--force`. Setting `sections.<key>` (a fixed section's heading) rewrites that heading in every finding. |
| `report config unset <path>...` | Removes config keys; severities, sections and required sections go back to the defaults. |
| `report validate [id...]` | Checks the report, or only the findings, pages and scope rows named, and prints the problems. Exits 1 on any error. A problem in a finding, page or `report.yaml` carries the file's `rev`. |
| `report validate --records [id...]` | The same check, with the records it checked printed first, as the `get` commands print them with `--lines`: the config, findings, pages, scope rows and evidence, orphans included; with IDs, only those and their evidence. One read gives a tool that edits the report everything it shows, and problems that match it. |
| `report validate -` | Checks the records on stdin as if they were written, together, so a finding may cite a scope row from the same stream: an existing ID is a replacement, no ID is new, and a `config` record is the new `report.yaml`. A clean stream passes through unchanged; otherwise only problems come out (at path `-` and the record's line) and it exits 1, so `report validate - < new.jsonl \| report finding add` adds nothing when the input is broken. |
| `report assemble [--check]` | Prints the report record, then warning problems for what assembly left out. `--check` refuses error-level problems without a report record and exits 1; otherwise it prints the default stream and a summary of what a renderer would get. |
| `report table` | A filter: shows the records on stdin as the built-ins show theirs, otherwise passes every record on unchanged and in order. In a terminal it draws tables, with records of kinds report has no table for as JSON lines after them, and sends problems on stdin to stderr. An upstream problem, an error included, passes through and never changes the exit status; only this command's own malformed input or I/O failure exits 1: `report finding get \| jq -c 'select(.severity=="high")' \| report table`. |
| `report completion <shell>` | Prints the completion script for `bash`, `zsh`, `fish` or `powershell`. |
| `report help [command]` | Lists the built-in commands, then the plugins on your `PATH`, each described the same way. A plugin a built-in hides is marked shadowed; one whose `requires` this report doesn't fit is hidden, and `--all` lists it marked incompatible. With a command, prints its usage, as `report <command> --help` does; a plugin's comes from its `--describe` summary and usage. Help about one command is text only; the list with `--json` is how tools find plugins by `roles`, `input` and `output`. |
| `report version` | Prints the report version, the record schema version and the report format version. |

## Input and output

**Input.** Every command reads the report found from `--report <dir>` if you pass it, then `$REPORT_REPORT_DIR`, then the nearest folder at or above the current one that holds `report.yaml`. To see which one that is, run `report ls --current`. To see which reports a folder holds, run `report ls`. Commands that read records take JSON Lines from stdin.

**Output.** Each command prints a table in a terminal and JSON Lines in a pipe, or when you pass `--json`. In a terminal:

- A list is a bordered table in your terminal's own colours, with severities coloured and a findings table followed by a count per severity.
- `finding get` and `page get` with IDs show each one for reading: ID, title, severity, scope and path between rules, then the markdown as written, with headings coloured and prose wrapped at 80 columns. It copies cleanly. `--table` gives the table instead.
- Problems on stderr are compiler-style: `error[rule] message`, `--> path:line`, the source line with a caret under the column when known, then the totals.
- `NO_COLOR` or `TERM=dumb` drops the colour and keeps the layout. Piped output is never styled.

**Flags.** Flags are GNU-style (`--json`, not `-json`). `--report` and `--json` work on every command, before or after its name. Most commands take flags before, among or after the arguments; the `set` commands take them before the ID, because what follows the ID are values and a value may start with `-`. One of the command's own flags among those values is refused rather than written; put `--` before the ID to write it as a value.

**Problems.** A broken file, an unknown ID or a bad input line is a `problem` record in the output, after the good records, and a line on stderr. In a terminal table you get the stderr line only. Each problem names the `command` that found it. A command that reads records to change the report stops at an error-level problem on its input: it writes nothing, passes the problems on and exits 1. Warnings never stop anything. `report table` is a filter, not a sink: it passes an upstream problem on and still exits 0, so a pipeline that needs the producer's status uses `pipefail` or checks the problem records.

**Versions and completeness.** A command that uses a report-owned or shared record checks its explicit `schema_version` first: a version this report does not know is a `version` problem and no write happens. A missing version is the historical report shape and is still accepted; report does not infer legacy provenance from it. Read the current versions from `report version --json`. A sink can also take `--expect-records N` (`finding add`, `page add`): it refuses the batch unless stdin has exactly N non-blank records, so a producer that died after a clean prefix is caught. The count is for unattended input; `report table` stays a pass-through filter and does not gate or count.

**Revs.** Finding, page, scope and config records carry a `rev`. Pass it back as `--if-rev` and the write is refused if the thing changed since you read it. `--dry-run` on any write prints what it would do, revs included, and writes nothing.

## Extensions

When a command isn't built in, `report <command>` runs `report-<command>` from your `PATH` and passes it the arguments unchanged. A plugin is trusted code: it runs with your permissions and is not sandboxed, so install and run only plugins you trust. A `--report` given before the plugin's name reaches it as `$REPORT_REPORT_DIR`. In a terminal, a plugin whose `--describe` says `"output":"records"` prints tables like a built-in: report runs it with its stdout piped through `report table` (its problems stay the stderr lines it printed), unless you pass `--json`, `--help`, `-h` or `--describe`. Output that doesn't start with a record, such as the plugin's own help text, comes through unchanged. A plugin can be anything that reads and writes JSON Lines, such as a scanner importer, a CVSS scorer, a check for your house style or a PDF renderer.

![report help parse-scan shows the importer plugin's help, drawn from its description; its output is piped through report scope match, which drops an out-of-scope host, into report finding add](docs/demo/pipeline.gif)

```sh
set -o pipefail
report parse-scan < scan.csv | report scope match --drop-out-of-scope | report finding add
```

`parse-scan` is a small demo importer from [`docs/demo/setup.sh`](docs/demo/setup.sh); report doesn't ship it. For ready-made plugins, see [report-plugins](https://github.com/astr4liteEx/report-plugins).

Go plugins can use the optional [`sdk`](sdk) module, which depends only on the standard library. Its version matches report's, so `sdk/v0.3.0` goes with report `v0.3.0`. A plugin outside this checkout requires `github.com/astr4liteEx/report/sdk v0.3.0` in its `go.mod`. The plugin below adds `"source": "manual"` to every finding record and passes all other records through unchanged:

```go
package main

import (
	"fmt"
	"io"

	"github.com/astr4liteEx/report/sdk"
)

func main() {
	sdk.Main(sdk.Plugin{
		Description: sdk.Description{
			Summary: "Mark findings as found by hand",
			Usage:   "report mark-manual < findings.jsonl",
			Input:   "records", Output: "records",
		},
		Run: func(_ []string, stdin io.Reader, stdout, stderr io.Writer) int {
			code := 0
			for rec, err := range sdk.Records(stdin) {
				if err != nil {
					fmt.Fprintln(stderr, "report-mark-manual: stdin:", err)
					code = 1
					continue
				}
				line := rec.Raw
				if rec.Kind == "finding" {
					line, _ = sdk.SetMember(rec.Raw, "source", "manual")
				}
				stdout.Write(append(line, '\n'))
			}
			return code
		},
	})
}
```

Build it as `report-mark-manual` somewhere on your `PATH`, and `report help` will list it. The same plugin in [Python](sdk-python) uses the Python SDK in that folder. The [plugin guide](docs/plugin-guide.md) walks through building and checking a plugin in any language.

The public read surface is the command and record protocol: `report validate --records --json` reads a whole report from one state, and `report version --json` gives its schema versions. The SDK is the plugin wire SDK and caller, not a report read/write library; `internal/report` stays private. See [the read surface](docs/plugin-protocol.md#read-surface).

> [!WARNING]
> A shell pipeline's exit status is that of its last command. A parser that reports its failure as an error-level `problem` record stops `report finding add` from writing anything; one that just dies partway through can still leave a partial import, and without `set -o pipefail` the pipeline looks fine. When a partial import would cause problems, write the records to a file first: `report-x < in > out.jsonl && report finding add < out.jsonl`.

Companion projects build on report:

| Project | What it adds |
| --- | --- |
| [**report-tui**](https://github.com/astr4liteEx/report-tui) | A text user interface for working on a report without memorising the commands. |
| [**report-plugins**](https://github.com/astr4liteEx/report-plugins) | Stock plugins for common jobs, ready to put on your `PATH`. |
| [**prosecheck**](https://github.com/astr4liteEx/prosecheck) | Offline writing checks used by the stock plugin checkers. |

report-tui and report-plugins follow the [plugin protocol](docs/plugin-protocol.md), so once on your `PATH` they run through report: `report-tui` runs as `report tui`, and `report help` lists each of them.

## Settings

A report's settings live in `report.yaml` beside its `scope.csv`. `report new` writes the defaults; `report config get`, `report config set` and `report config unset` read and change them.

```yaml
format: 2
severities: [critical, high, medium, low, info]
required_sections: [description, remediation, poc]
sections:
  remediation: Recommendation
rules:
  textBeforeHeading: warning
x-spag:
  dialect: gb
```

| Key | Meaning |
| --- | --- |
| `format` | Report format version; `2` is the version report reads. |
| `severities` | The allowed levels, most severe first, and the order findings sort in. |
| `required_sections` | Sections every finding must have and fill. `[]` requires none. |
| `sections` | Renames the fixed `description`, `remediation` and `poc` headings. |
| `rules` | Gives a `report validate` rule or a plugin rule `error` or `warning`. |
| `x-<plugin>` | A plugin's settings. report keeps and edits them; it never reads them. |

Other keys are warned about and never reach the assembled report. Change the config with `report config set` rather than by hand, so a renamed severity or heading is rewritten in every finding that uses it.

## Exit codes

| Code | Meaning |
| --- | --- |
| 0 | Success. |
| 1 | Problems in the report, in its input, or in what you asked for: an unknown ID, a missing file, a declined confirmation, or a write that did not happen. |
| 2 | Usage error: wrong flags or arguments, or `remove` without `--yes` off a terminal. |
| 3 | A file changed while report was writing it. Nothing was written; run the command again. |

A plugin's own exit code passes through `report <plugin>`; `126` means the plugin could not be started. When report draws a plugin's tables, a plugin that exits 0 but prints a line that isn't a record gives `1`, and one killed by a signal gives 128 and the signal's number. A stale `--if-rev` is a `rev` problem and exits 1.

> [!TIP]
> Every command that changes a report keeps the author's comments, quoting and line endings, and is all or nothing: it checks everything first, writes every file it touches or none, and reads every file again just before it commits. A file that changed before any replacement is refused with exit 3 and nothing is written. Use them from scripts in place of editing files by hand.

## Recipes

**Check a report before an export.** `report assemble --check` runs the validation rules first and prints no report record on an error:

```sh
report assemble --check | report render-md --out ~/share/acme --client "Acme Ltd"
```

**Copy a finding with its evidence** into another report:

```sh
report finding get --assets F-003 | jq 'del(.id)' | report finding add --report ../other
```

**Import scanner output** and match it to scope:

```sh
set -o pipefail
report parse-scan < scan.csv | report scope match --drop-out-of-scope | report finding add
```

**Find the report a folder belongs to**, then validate it:

```sh
report ls --current
report validate
```

## Development

```sh
go test ./...
scripts/check.sh   # everything CI runs: vet, staticcheck, race tests, the Python SDK, govulncheck and a check of the release binary
scripts/release.sh --snapshot   # the Linux release archives from HEAD, into dist/
```

report and the Go SDK are two Go modules; `go.work` puts them in one workspace, so report builds against the SDK in `sdk/`. A release tags both on one commit, `vX.Y.Z` and `sdk/vX.Y.Z`, with `go.mod` requiring that SDK version. The Python SDK (`sdk-python/`) carries the same version in `pyproject.toml`; `scripts/release.sh` checks all of this. `scripts/check.sh` needs `python3` and [`uv`](https://docs.astral.sh/uv/) for it. The SDKs share the conformance cases in [`testdata/sdk`](testdata/sdk).

| Document | Contents |
| --- | --- |
| [`docs/report-format.md`](docs/report-format.md) | The report folder (`report.yaml`, `scope.csv`, finding files) and every `report validate` rule. |
| [`docs/plugin-protocol.md`](docs/plugin-protocol.md) | What a plugin must do: naming, `--describe`, records, output, exit codes and how it works with a report. |
| [`docs/plugin-guide.md`](docs/plugin-guide.md) | How to build a plugin step by step, the checks it should pass, and which SDK functions to use. |
| [`docs/table-layout.md`](docs/table-layout.md) | report owns the six-column inventory table: the section, columns, the neutral `x-table` rows it reads, and the assetlist row contract. |
| [`schema/`](schema) | JSON Schemas for each record kind: `finding`, `page`, `scope`, `config`, `evidence`, `problem`, `report`, `command`, `location` and `version`. |
| [`GLOSSARY.md`](GLOSSARY.md) | The project's terms, as the code and docs use them. |

The README's GIFs are recorded with [VHS](https://github.com/charmbracelet/vhs) from the tapes in [`docs/demo/`](docs/demo). To re-record one (`quick-start`, `validate` or `pipeline`):

```sh
docs/demo/setup.sh && vhs docs/demo/quick-start.tape
```

## License

[MIT](LICENSE).
