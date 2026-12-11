# report plugin protocol

A plugin is an extension the core runs as `report <command>`; it also runs on
its own. The shared [record protocol](../../chainkit/docs/protocol.md) and
[CLI style](../../chainkit/docs/style.md) are the parent contract. This page
adds what is specific to report: its environment, discovery details, report
access, extension schemas and requirements. The report-owned record shapes live
in [`schema/`](../schema). Optional SDKs implement the current protocol for
[Go](../sdk) and [Python](../sdk-python); see the
[plugin guide](plugin-guide.md).

The shared pages describe the target for the rebuild; report and its SDKs may
not yet implement every change. The links above work in the local `tools`
checkouts and need published URLs when chainkit has one.

## Finding and running a plugin

Follow the shared dispatch and discovery rules in CLI style §6.2. report's
`help` lists a shadowed plugin with `shadowed: true`. The shared `command`
record uses `source: "extension"` for a plugin.

## Trust

A plugin is trusted code, not data. report runs it with your own permissions
and does not sandbox it; `report help` and `report validate` run a plugin's
`--describe` code too. An incompatible plugin is hidden or warned about, but
that is compatibility, not a security boundary. `report help` states this and
`report <plugin>` warns once before it runs. Install and run only plugins you
trust.

## Environment

Set when report starts the plugin. A plugin runs without any of them: started directly, it falls back as shown.

| Variable | Value | Fallback when absent |
| --- | --- | --- |
| `REPORT_BIN` | Absolute path of the report that started the plugin. Call back into report through it, so the plugin and the core agree on the format | `report` from `PATH` |
| `REPORT_REPORT_DIR` | Absolute path of the report folder, found from `$REPORT_REPORT_DIR` or the nearest folder holding `report.yaml`. Unset when there is no report, and when the plugin runs on its own: to open a finding file, use `lines.file` from `$REPORT_BIN finding get --json --lines` | The plugin's own `--report` flag, or none |

## `--help` and `__complete`

Like `--describe`, these do no work, need no report and read no stdin:

- `--help` (or `-h`) alone: print the usage and what the plugin does, as text, and exit 0. This is the plugin's help when it runs on its own (`report-<plugin> --help`), and `report <plugin> --help` reaches it too, since report passes a plugin's arguments through. `report help <plugin>` (or `report --help <plugin>`) doesn't run it: report draws help from `--describe` (the `summary`, `input`, `output`, `roles` and the plugin's path, then `usage` as the example) in the same style as a built-in's help. report doesn't know a plugin's flags, so `usage` should name them. Keep the two in agreement; the SDKs answer `--help` from the same description.
- `__complete <args...> <word>`: shell completion, in cobra's format. Print one candidate per line, `value` or `value<TAB>description`, starting with `<word>` (ignore case), then a last line `:<directive>`: `:4` for "only these", `:0` to let the shell add file names, `:16` for directories only. Exit 0. report calls it with stdin from `/dev/null` and the 2-second `--describe` timeout; if the plugin fails, times out or prints anything else, the shell completes file names.

Each current SDK's `run` answers both; give the plugin a completion function for candidates.

## `--describe`

The shared `--describe` contract is in protocol §5. report adds the optional
`requires` and `schemas` members described below:

```json
{"summary":"Parse nuclei JSON Lines into finding records","usage":"report parse-nuclei < results.jsonl","version":"0.3.1","input":"jsonl/nuclei","output":"records"}
```

The current report shape is `$defs/description` in
[`chainkit/schema/command.schema.json`](../../chainkit/schema/command.schema.json). A plugin that
is slower, fails or prints anything else is still listed by `report help`, with
a warning and no summary. report acts on `"output":"records"` to show the
plugin's records as tables on a terminal (see Output and exit codes).
`report help` carries every member of the answer into the plugin's `command`
record, unknown ones too, except `schemas` and the members that are report's:
`kind`, `name`, `source`, `path`, `shadowed` and `incompatible`.

### `requires`

`requires` says which host output the plugin depends on. List each record
kind it reads in `schema_versions`, as an inclusive range, and report's report
format in `format`: `{"schema_versions": {"finding": {"min": 3, "max": 3}, "config": {"min": 3, "max": 3}}, "format": {"min": 2, "max": 2}}`. A kind or
range left out is unconstrained; a bound left out is open. Every listed kind
must be advertised by `report version --json` and in range. Missing advertised
kinds, unknown requirement members and an absent or invalid format when one
is required all mean compatibility is unknown and count as incompatible.
`report help` hides an incompatible plugin, `report help --all` lists it with
`incompatible: true`, and `report <command>` still runs it after one warning on
stderr. The old tool-wide `schema_version` requirement is rejected.

### `schemas`

A plugin that writes `x-` names declares JSON Schemas for their values, and `report validate` checks them:

```json
{"summary":"Export findings to the Acme API","schemas":{
  "finding":{"x-api-export-id":{"type":"string"}},
  "config":{"type":"object","properties":{"url":{"type":"string"}}}}}
```

- `finding`, `page`, `scope`: each frontmatter key or scope column the plugin owns, to a schema for its value. A scope value is the CSV text, a string.
- `config`: the schema for the plugin's whole `x-<command>` section of `report.yaml`.
- `kinds`: each `x-` record kind, to a schema for the whole record (checked by `report validate -`).

Schemas are draft 2020-12; a `$schema` naming another draft is refused. A `$ref` may point inside the schema or at one of report's schemas by its `$id` (`https://github.com/astr4liteEx/rpt/schema/scope.schema.json`); report never follows any other, so a `file://` or web ref makes the schema unusable. The canonical `$id` namespace is the historical `rpt/` one (N10). The `report/` spelling this page used to show resolves as a compatibility alias for the same resource, but new schemas should use `rpt/`. No versioned namespace rename is planned until report publishes or an external `$ref` consumer appears. A plugin named `<command>` owns `x-<command>` and the names starting `x-<command>-`; a schema for any other name is ignored, with a warning. When two plugins own a name (`api` and `api-export` both declaring `x-api-export-id`), both schemas apply, with a warning.

`report validate` asks for `--describe` only from the plugins that could own an `x-` name the report uses, so a report with none runs no plugins. A value that breaks a schema is a `pluginSchema` error at the key's file and line, naming the place inside the value and the plugin: `x-api-export-id: /0: got number, want string (schema from api-export)`. A plugin that fails or times out, or a schema that doesn't compile, is a `pluginSchema` warning at path `.`, and the names involved go unchecked. An `x-` name no plugin on `PATH` owns is not checked and not reported, so a report moved to a machine without the plugin stays quiet.

## Records

Follow the shared protocol's records and streams rules. report owns `finding`,
`page`, `scope`, `config`, `evidence`, `report` and `location`; plugin kinds
are named `x-<command>-…`. The shared base kinds `problem`, `command` and
`version` are defined by chainkit and are version 1; report's own kinds are
version 3. Every record report newly produces carries its `schema_version`,
including records nested in a report. A missing version still means 1 when
reading; do not infer legacy provenance from it.

A command that uses a record validates its explicit `schema_version` before
acting: a different version from the one in `report version --json` is a
`version` error problem, and a write writes nothing. An absent version is
accepted as the historical report shape. Read `report version --json` and
declare every kind your plugin depends on in `requires.schema_versions`; do not
assume a future version decodes.

## Output and exit codes

- **report draws the tables for you** when the plugin's `--describe` says `"output":"records"` and `report <plugin>` runs on a terminal: report runs the plugin as its child, with stdout a pipe, and shows the records the way `report table` does. report's own kinds get report's tables; other kinds print as JSON lines after them; `problem` records are left out, since the plugin has put them on stderr. stdin and stderr are report's own, so prompts on `/dev/tty` work, and Ctrl-C at the terminal reaches the plugin directly. The exit code is the plugin's, or `1` when it exited 0 but printed a line that isn't a record; a plugin killed by a signal shows nothing and gives 128 and the signal's number. An argument that is `--json`, `--help`, `-h` or `--describe` or starts with `__complete`, `report --json <plugin>`, and a stdout that isn't a terminal run the plugin in report's place as usual. Output that doesn't start with `{` (help or version text from a subcommand) passes through unchanged. So declare `"output":"records"` only when the plugin prints records on every run that isn't one of those; a plugin that draws on the terminal itself leaves it out.

## Working with a report

- **Read** through report, never by parsing report files: `$REPORT_BIN finding get --json` (add IDs for only those findings; add `--lines` for each finding file's absolute path, `lines.file`, and where each frontmatter key (`lines.keys`, `{line, column}`) and section (`lines.sections`) sits in it; to load a whole finding file, open `lines.file`, never `$REPORT_REPORT_DIR/<path>`, which is unset when the plugin runs on its own), `$REPORT_BIN scope get --json` (add `--lines` for scope.csv's absolute path, `lines.file`, and the line each row starts on, `lines.row`; a quoted field can span lines, so never count rows yourself), `$REPORT_BIN config get --json` (one `config` record: the report's `severities`, most severe first, each fixed section's heading in `sections`, `required_sections` and `rules`, with the defaults filled in; a finding's `sections` are keyed by the fixed keys and custom headings), `$REPORT_BIN page get --json` (the pages of report-level prose, each with its markdown `body`; `finding get` and `page get` take `--assets` for every file listed or linked, as `asset` objects), `$REPORT_BIN assemble` (the stream is total: one `report` record first, made for renderers, then zero or more warning `problem` records for what assembly left out, in report validate's problem order. Read every record and take the `report` one; never treat a warning as the report, and don't stop on it. The report has `severities`, its section headings as `sections` (`[{key, heading}]`), and `pages` in reading order around the findings, as `order` gives it; its findings and pages are `finding` and `page` records, each with its `path` and its `assets`, `{ref, path, file, source, media_type, text, image}`, one per source and ref; each target carries its scope row as `row`; the links in a section's text name each file's absolute path, as inline links, so every section stands on its own. `$REPORT_BIN assemble --check` runs report validate's rules first: any error-level problem means only those error problems and exit 1, with no report record; warnings alone give the same total stream and a summary of what a renderer would get), `$REPORT_BIN ls --current --json` (the report root, as a `location` record, for files a plugin keeps in the report folder; don't search for `report.yaml` yourself), `$REPORT_BIN validate --records` (everything at once, from one read: the `config` record, every `finding`, `page` and `scope` record, as the `get` commands give them with `--lines`, then every `evidence` record, orphans included, then validate's problems; with IDs, only those findings, pages and scope rows and their evidence; a file that doesn't read has no record, only its problem). Every command reads the report while no write is committing, so its records are one state of the report; separate commands can see different states.
- **Change** a report only through report; editing report files directly is outside the protocol. Every write is atomic and keeps the author's formatting:
  - Findings: pipe `finding` records into `$REPORT_BIN finding add`. For unattended input, add `--expect-records N` (also on `page add`): report refuses the batch unless stdin has exactly N non-blank records, so a producer that died after a clean prefix is caught; this is a count check, not a new record kind. To bring files with a finding, give it `assets`, each a `ref` (as the finding's evidence or text writes it) and a `file` (absolute, or relative to the folder add runs in): add copies each file into `findings/evidence/`, or points at it where it is when it's already in the report, rewrites every reference to the ref, and lists an asset nothing references in `evidence`. An absolute path in `evidence` or a link counts as an asset of its own. A missing or unreadable file refuses the whole batch (rule `evidence`). `page add` does the same for pages. `$REPORT_BIN finding set <id> <path> <value>...` changes one value, where the path is a frontmatter key, `sections.<key>` (the text from stdin when no value is given) or `x-<plugin>.<key>`, and several values make a list; `finding unset <id> <path>...` removes them; `$REPORT_BIN finding remove --yes <id>...` removes findings (their evidence files stay; a freed highest ID may be given out again, since report keeps no history). Writes check form only; whether the report's rules hold is `report validate`'s to say.
  - **`remove` asks** when stdin and stderr are terminals; a plugin isn't one, so pass `--yes`, or it exits 2 and removes nothing.
  - **Flags before the ID** on `set`: everything after the ID is a value, so a value may start with `-`. One of the command's own flags among the values is a usage error (exit 2), not a value; to write such a value, put `--` before the ID.
  - Evidence: pipe `evidence` records, each naming its owner (`finding` or `page`), the `file` to add and, to link it, a `section` and `text`, into `$REPORT_BIN evidence add`; or run `$REPORT_BIN evidence add <owner> <file>... [--link <section> --text <caption>]`. `evidence set <owner> <ref> caption|path <value>` recaptions or moves a file, `evidence remove --yes <owner> <ref>` detaches one, and `$REPORT_BIN evidence get --orphans` and `evidence prune --yes` find and remove files nothing references.
  - Pages: pipe `page` records into `$REPORT_BIN page add`; `page set <id> <path> <value>...` and `page unset` change them as for findings (path `body` for the text), and `page remove --yes <id>...` removes them.
  - Scope: pipe `scope` records into `$REPORT_BIN scope add`; `$REPORT_BIN scope set <id> <column> <value>` changes a cell (renaming an ID rewrites every citing target), `scope unset <id> <column>...` blanks cells, and `$REPORT_BIN scope remove --yes <id>...` removes rows. A row a finding cites, or a change a citing target no longer fits, is refused unless `--force` (leave it dangling) or `--cleanup` (drop those targets).
  - **All or nothing.** A write checks everything first: one refused record or ID and nothing is written. A write that touches several files stages them all, reads each again, and refuses (rule `rev`, "changed since read") if any changed since it read them. Immediately before it replaces anything it reads every file it read once more, and it reads each target once more immediately before replacing it. A change found before any file is replaced stops the write with exit 3 and nothing written, so run the command again. A write in the moment between a target's last read and its rename can still be overwritten, and a change found after an earlier step has gone in leaves the journal for the next command to finish. Refusals are error-level `problem` records on stdout, and stderr text, exit 1: rule `exists` for an unknown ID, `rev` for a stale rev, `write` for anything else refused. A write that stops partway through its commit (power loss, a kill) is finished by the next report command on the report, from a journal it keeps in the report folder.
  - **Revs.** Finding, page, scope, config and evidence records carry a `rev`: opaque, compared for equality only. A plugin that computes a change from what it read passes the rev back, `--if-rev <rev>` (or `--if-rev <id>=<rev>`, repeatable, when the command names several things), and the write is refused if the thing changed since. The records a write prints carry the new revs.
  - **`--dry-run`** on every write checks it and prints exactly what the write would, revs included, and writes nothing.
- **Check** things the core doesn't by emitting `problem` records under your own rule names; `report validate`'s rule names are listed in [`chainkit/schema/problem.schema.json`](../../chainkit/schema/problem.schema.json). To point at a line, take it from `$REPORT_BIN finding get --json --lines` or, for a scope row, `$REPORT_BIN scope get --json --lines`. Give a problem about a finding, page or `report.yaml` that file's `rev`, as `report validate` does, so a fixer can pass it as `--if-rev`. In a finding, line `text + n` of a section is line n+1 of that section's text. A `column` (1-based byte in the line) may follow the line.
- **Ask, don't re-derive.** report is the only parser of report files. A stock plugin (shipped in report-plugins) or a community plugin never parses finding files, `report.yaml` or `scope.csv` itself. Loading a finding file whole and read-only, at the path report gives (for example to lint it or scan it for secrets, or to hand it unchanged to a tool that does), is not parsing it; working out its frontmatter or sections yourself is, so take those from `finding get --json --lines`. When it needs something report doesn't give and every plugin would want it, that is a feature request for report, not code in the plugin. A local plugin, one you keep for yourself, may do whatever works for you.
- A plugin reading records checks every `schema_version` it depends on against `$REPORT_BIN version --json`, whose `schema_versions` map names the current output version of each kind; `format` is the report format. It advertises only kinds report's built-ins newly produce, not its own extension output.
- A report holds no engagement details: no client, title or dates. A renderer takes them from its own input (flags, environment, its own file), as in `report assemble | report-render-pdf --client Acme --period 2026-11-02..2026-11-06 --out report.pdf`. The report record does carry the report's section headings, `sections`, so a renderer needs nothing but stdin.

## Read surface

The public read contract is the command and record protocol on this page. `$REPORT_BIN validate --records --json` is the supported one-read batch when a tool needs a whole report from one state; add `$REPORT_BIN version --json` for the schema versions. The internal report model is private: report adds no public read/write library and no daemon, and the command and record protocol stays first. If a consumer needs a deeper public read surface, that is decided with Q4/A4 in plan 07.1 when the adapter is built, against a named consumer, a version and compatibility rule, and the owner's release cost. Until then, read through `$REPORT_BIN` and never parse report files.

## Settings

A plugin keeps its settings in the report config under its own key, `x-<plugin>` (`x-lint:`, `x-spag:`, and so on). report keeps and edits these sections but never reads them, never warns about them, and never copies them into the assembled report. A plugin reads only its own section, so plugins never clash.

- **Per report:** the `x-<plugin>` section of `report.yaml`, set with `$REPORT_BIN config set x-<plugin>.<key> <value>` (or the whole section, `config set x-<plugin> '{...}'`) and removed with `config unset`.
- **Per user:** `$XDG_CONFIG_HOME/report/plugins/<plugin>/config.yaml` (default `~/.config/report/plugins/<plugin>/config.yaml`), holding the same keys as the report section. Files the plugin needs beside it, such as word lists, live in the same folder.
- **Read them merged:** `$REPORT_BIN config get --merged x-<plugin>` gives one `config` record whose `x-<plugin>` member is the user file with the report's section laid over it: maps merge key by key, lists and plain values are replaced. With no report in reach it is the user file alone; with neither, `{}`.
- **Precedence:** the plugin's built-in defaults, then the user file, then the report section, then flags. Decode the merged section over your defaults, then parse flags.
