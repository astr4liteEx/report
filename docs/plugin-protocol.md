# rpt plugin protocol

A plugin is an extension the core runs as `rpt <command>`; it also runs on
its own. The shared [record protocol](../../chainkit/docs/protocol.md) and
[CLI style](../../chainkit/docs/style.md) are the parent contract. This page
adds what is specific to rpt: its environment, discovery details, report
access, extension schemas and requirements. The rpt-owned record shapes live
in [`schema/`](../schema). Optional SDKs implement the current protocol for
[Go](../sdk), [Rust](../sdk-rust) and [Python](../sdk-python); see the
[plugin guide](plugin-guide.md).

The shared pages describe the target for the rebuild; rpt and its SDKs may
not yet implement every change. The links above work in the local `tools`
checkouts and need published URLs when chainkit has one.

## Finding and running a plugin

Follow the shared dispatch and discovery rules in CLI style §6.2. rpt's
`help` lists a shadowed plugin with `shadowed: true`. The shared `command`
record uses `source: "extension"` for a plugin.

## Environment

Set when rpt starts the plugin. A plugin runs without any of them: started directly, it falls back as shown.

| Variable | Value | Fallback when absent |
| --- | --- | --- |
| `RPT_BIN` | Absolute path of the rpt that started the plugin. Call back into rpt through it, so the plugin and the core agree on the format | `rpt` from `PATH` |
| `RPT_REPORT_DIR` | Absolute path of the report folder, found from `$RPT_REPORT_DIR` or the nearest folder holding `rpt.yaml`. Unset when there is no report, and when the plugin runs on its own: to open a finding file, use `lines.file` from `$RPT_BIN finding get --json --lines` | The plugin's own `--report` flag, or none |

## `--help` and `__complete`

Like `--describe`, these do no work, need no report and read no stdin:

- `--help` (or `-h`) alone: print the usage and what the plugin does, as text, and exit 0. This is the plugin's help when it runs on its own (`rpt-<plugin> --help`), and `rpt <plugin> --help` reaches it too, since rpt passes a plugin's arguments through. `rpt help <plugin>` (or `rpt --help <plugin>`) doesn't run it: rpt draws help from `--describe` (the `summary`, `input`, `output`, `roles` and the plugin's path, then `usage` as the example) in the same style as a built-in's help. rpt doesn't know a plugin's flags, so `usage` should name them. Keep the two in agreement; the SDKs answer `--help` from the same description.
- `__complete <args...> <word>`: shell completion, in cobra's format. Print one candidate per line, `value` or `value<TAB>description`, starting with `<word>` (ignore case), then a last line `:<directive>`: `:4` for "only these", `:0` to let the shell add file names, `:16` for directories only. Exit 0. rpt calls it with stdin from `/dev/null` and the 2-second `--describe` timeout; if the plugin fails, times out or prints anything else, the shell completes file names.

Each current SDK's `run` answers both; give the plugin a completion function for candidates.

## `--describe`

The shared `--describe` contract is in protocol §5. rpt adds the optional
`requires` and `schemas` members described below:

```json
{"summary":"Parse nuclei JSON Lines into finding records","usage":"rpt parse-nuclei < results.jsonl","version":"0.3.1","input":"jsonl/nuclei","output":"records"}
```

The current rpt shape is `$defs/description` in
[`chainkit/schema/command.schema.json`](../../chainkit/schema/command.schema.json). A plugin that
is slower, fails or prints anything else is still listed by `rpt help`, with
a warning and no summary. rpt acts on `"output":"records"` to show the
plugin's records as tables on a terminal (see Output and exit codes).
`rpt help` carries every member of the answer into the plugin's `command`
record, unknown ones too, except `schemas` and the members that are rpt's:
`kind`, `name`, `source`, `path`, `shadowed` and `incompatible`.

### `requires`

`requires` says which host output the plugin depends on. List each record
kind it reads in `schema_versions`, as an inclusive range, and rpt's report
format in `format`: `{"schema_versions": {"finding": {"min": 3, "max": 3}, "config": {"min": 3, "max": 3}}, "format": {"min": 2, "max": 2}}`. A kind or
range left out is unconstrained; a bound left out is open. Every listed kind
must be advertised by `rpt version --json` and in range. Missing advertised
kinds, unknown requirement members and an absent or invalid format when one
is required all mean compatibility is unknown and count as incompatible.
`rpt help` hides an incompatible plugin, `rpt help --all` lists it with
`incompatible: true`, and `rpt <command>` still runs it after one warning on
stderr. The old tool-wide `schema_version` requirement is rejected.

### `schemas`

A plugin that writes `x-` names declares JSON Schemas for their values, and `rpt validate` checks them:

```json
{"summary":"Export findings to the Acme API","schemas":{
  "finding":{"x-api-export-id":{"type":"string"}},
  "config":{"type":"object","properties":{"url":{"type":"string"}}}}}
```

- `finding`, `page`, `scope`: each frontmatter key or scope column the plugin owns, to a schema for its value. A scope value is the CSV text, a string.
- `config`: the schema for the plugin's whole `x-<command>` section of `rpt.yaml`.
- `kinds`: each `x-` record kind, to a schema for the whole record (checked by `rpt validate -`).

Schemas are draft 2020-12; a `$schema` naming another draft is refused. A `$ref` may point inside the schema or at one of rpt's schemas by its `$id` (`https://github.com/astr4liteEx/rpt/schema/scope.schema.json`); rpt never follows any other, so a `file://` or web ref makes the schema unusable. A plugin named `<command>` owns `x-<command>` and the names starting `x-<command>-`; a schema for any other name is ignored, with a warning. When two plugins own a name (`api` and `api-export` both declaring `x-api-export-id`), both schemas apply, with a warning.

`rpt validate` asks for `--describe` only from the plugins that could own an `x-` name the report uses, so a report with none runs no plugins. A value that breaks a schema is a `pluginSchema` error at the key's file and line, naming the place inside the value and the plugin: `x-api-export-id: /0: got number, want string (schema from api-export)`. A plugin that fails or times out, or a schema that doesn't compile, is a `pluginSchema` warning at path `.`, and the names involved go unchecked. An `x-` name no plugin on `PATH` owns is not checked and not reported, so a report moved to a machine without the plugin stays quiet.

## Records

Follow the shared protocol's records and streams rules. rpt owns `finding`,
`page`, `scope`, `config`, `evidence`, `report` and `location`; plugin kinds
are named `x-<command>-…`. The shared base kinds `problem`, `command` and
`version` are defined by chainkit and are version 1; rpt's own kinds are
version 3. Every record rpt newly produces carries its `schema_version`,
including records nested in a report. A missing version still means 1 when
reading; do not infer legacy provenance from it.

## Output and exit codes

- **rpt draws the tables for you** when the plugin's `--describe` says `"output":"records"` and `rpt <plugin>` runs on a terminal: rpt runs the plugin as its child, with stdout a pipe, and shows the records the way `rpt table` does. rpt's own kinds get rpt's tables; other kinds print as JSON lines after them; `problem` records are left out, since the plugin has put them on stderr. stdin and stderr are rpt's own, so prompts on `/dev/tty` work, and Ctrl-C at the terminal reaches the plugin directly. The exit code is the plugin's, or `1` when it exited 0 but printed a line that isn't a record; a plugin killed by a signal shows nothing and gives 128 and the signal's number. An argument that is `--json`, `--help`, `-h` or `--describe` or starts with `__complete`, `rpt --json <plugin>`, and a stdout that isn't a terminal run the plugin in rpt's place as usual. Output that doesn't start with `{` (help or version text from a subcommand) passes through unchanged. So declare `"output":"records"` only when the plugin prints records on every run that isn't one of those; a plugin that draws on the terminal itself leaves it out.

## Working with a report

- **Read** through rpt, never by parsing report files: `$RPT_BIN finding get --json` (add IDs for only those findings; add `--lines` for each finding file's absolute path, `lines.file`, and where each frontmatter key (`lines.keys`, `{line, column}`) and section (`lines.sections`) sits in it; to load a whole finding file, open `lines.file`, never `$RPT_REPORT_DIR/<path>`, which is unset when the plugin runs on its own), `$RPT_BIN scope get --json` (add `--lines` for scope.csv's absolute path, `lines.file`, and the line each row starts on, `lines.row`; a quoted field can span lines, so never count rows yourself), `$RPT_BIN config get --json` (one `config` record: the report's `severities`, most severe first, each fixed section's heading in `sections`, `required_sections` and `rules`, with the defaults filled in; a finding's `sections` are keyed by the fixed keys and custom headings), `$RPT_BIN page get --json` (the pages of report-level prose, each with its markdown `body`; `finding get` and `page get` take `--assets` for every file listed or linked, as `asset` objects), `$RPT_BIN assemble` (one `report` record, made for renderers, with the report's `severities`, its section headings as `sections` (`[{key, heading}]`), and `pages` in reading order around the findings, as `order` gives it; its findings and pages are `finding` and `page` records, each with its `path` and its `assets`, `{ref, path, file, source, media_type, text, image}`, one per source and ref; each target carries its scope row as `row`; the links in a section's text name each file's absolute path, as inline links, so every section stands on its own), `$RPT_BIN ls --current --json` (the report root, as a `location` record, for files a plugin keeps in the report folder; don't search for `rpt.yaml` yourself), `$RPT_BIN validate --records` (everything at once, from one read: the `config` record, every `finding`, `page` and `scope` record, as the `get` commands give them with `--lines`, then every `evidence` record, orphans included, then validate's problems; with IDs, only those findings, pages and scope rows and their evidence; a file that doesn't read has no record, only its problem). Every command reads the report while no write is committing, so its records are one state of the report; separate commands can see different states.
- **Change** a report only through rpt; editing report files directly is outside the protocol. Every write is atomic and keeps the author's formatting:
  - Findings: pipe `finding` records into `$RPT_BIN finding add`. To bring files with a finding, give it `assets`, each a `ref` (as the finding's evidence or text writes it) and a `file` (absolute, or relative to the folder add runs in): add copies each file into `findings/evidence/`, or points at it where it is when it's already in the report, rewrites every reference to the ref, and lists an asset nothing references in `evidence`. An absolute path in `evidence` or a link counts as an asset of its own. A missing or unreadable file refuses the whole batch (rule `evidence`). `page add` does the same for pages. `$RPT_BIN finding set <id> <path> <value>...` changes one value, where the path is a frontmatter key, `sections.<key>` (the text from stdin when no value is given) or `x-<plugin>.<key>`, and several values make a list; `finding unset <id> <path>...` removes them; `$RPT_BIN finding remove --yes <id>...` removes findings (their evidence files stay; a freed highest ID may be given out again, since rpt keeps no history). Writes check form only; whether the report's rules hold is `rpt validate`'s to say.
  - **`remove` asks** when stdin and stderr are terminals; a plugin isn't one, so pass `--yes`, or it exits 2 and removes nothing.
  - **Flags before the ID** on `set`: everything after the ID is a value, so a value may start with `-`. One of the command's own flags among the values is a usage error (exit 2), not a value; to write such a value, put `--` before the ID.
  - Evidence: pipe `evidence` records, each naming its owner (`finding` or `page`), the `file` to add and, to link it, a `section` and `text`, into `$RPT_BIN evidence add`; or run `$RPT_BIN evidence add <owner> <file>... [--link <section> --text <caption>]`. `evidence set <owner> <ref> caption|path <value>` recaptions or moves a file, `evidence remove --yes <owner> <ref>` detaches one, and `$RPT_BIN evidence get --orphans` and `evidence prune --yes` find and remove files nothing references.
  - Pages: pipe `page` records into `$RPT_BIN page add`; `page set <id> <path> <value>...` and `page unset` change them as for findings (path `body` for the text), and `page remove --yes <id>...` removes them.
  - Scope: pipe `scope` records into `$RPT_BIN scope add`; `$RPT_BIN scope set <id> <column> <value>` changes a cell (renaming an ID rewrites every citing target), `scope unset <id> <column>...` blanks cells, and `$RPT_BIN scope remove --yes <id>...` removes rows. A row a finding cites, or a change a citing target no longer fits, is refused unless `--force` (leave it dangling) or `--cleanup` (drop those targets).
  - **All or nothing.** A write checks everything first: one refused record or ID and nothing is written. A write that touches several files stages them all, reads each again, and refuses (rule `rev`, "changed since read") if any changed since it read them; it never overwrites an editor's save. Refusals are error-level `problem` records on stdout, and stderr text, exit 1: rule `exists` for an unknown ID, `rev` for a stale rev, `write` for anything else refused. A file that changes between that check and the commit stops the write with exit 3 and nothing written; run the command again. A write that stops partway through its commit (power loss, a kill) is finished by the next rpt command on the report, from a journal it keeps in the report folder.
  - **Revs.** Finding, page, scope, config and evidence records carry a `rev`: opaque, compared for equality only. A plugin that computes a change from what it read passes the rev back, `--if-rev <rev>` (or `--if-rev <id>=<rev>`, repeatable, when the command names several things), and the write is refused if the thing changed since. The records a write prints carry the new revs.
  - **`--dry-run`** on every write checks it and prints exactly what the write would, revs included, and writes nothing.
- **Check** things the core doesn't by emitting `problem` records under your own rule names; `rpt validate`'s rule names are listed in [`chainkit/schema/problem.schema.json`](../../chainkit/schema/problem.schema.json). To point at a line, take it from `$RPT_BIN finding get --json --lines` or, for a scope row, `$RPT_BIN scope get --json --lines`. Give a problem about a finding, page or `rpt.yaml` that file's `rev`, as `rpt validate` does, so a fixer can pass it as `--if-rev`. In a finding, line `text + n` of a section is line n+1 of that section's text. A `column` (1-based byte in the line) may follow the line.
- **Ask, don't re-derive.** rpt is the only parser of report files. A stock plugin (shipped in rpt-plugins) or a community plugin never parses finding files, `rpt.yaml` or `scope.csv` itself. Loading a finding file whole and read-only, at the path rpt gives (for example to lint it or scan it for secrets, or to hand it unchanged to a tool that does), is not parsing it; working out its frontmatter or sections yourself is, so take those from `finding get --json --lines`. When it needs something rpt doesn't give and every plugin would want it, that is a feature request for rpt, not code in the plugin. A local plugin, one you keep for yourself, may do whatever works for you.
- A plugin reading records checks every `schema_version` it depends on against `$RPT_BIN version --json`, whose `schema_versions` map names the current output version of each kind; `format` is the report format. It advertises only kinds rpt's built-ins newly produce, not its own extension output.
- A report holds no engagement details: no client, title or dates. A renderer takes them from its own input (flags, environment, its own file), as in `rpt assemble | rpt-render-pdf --client Acme --period 2026-11-02..2026-11-06 --out report.pdf`. The report record does carry the report's section headings, `sections`, so a renderer needs nothing but stdin.

## Settings

A plugin keeps its settings in the report config under its own key, `x-<plugin>` (`x-lint:`, `x-spag:`, and so on). rpt keeps and edits these sections but never reads them, never warns about them, and never copies them into the assembled report. A plugin reads only its own section, so plugins never clash.

- **Per report:** the `x-<plugin>` section of `rpt.yaml`, set with `$RPT_BIN config set x-<plugin>.<key> <value>` (or the whole section, `config set x-<plugin> '{...}'`) and removed with `config unset`.
- **Per user:** `$XDG_CONFIG_HOME/rpt/plugins/<plugin>/config.yaml` (default `~/.config/rpt/plugins/<plugin>/config.yaml`), holding the same keys as the report section. Files the plugin needs beside it, such as word lists, live in the same folder.
- **Read them merged:** `$RPT_BIN config get --merged x-<plugin>` gives one `config` record whose `x-<plugin>` member is the user file with the report's section laid over it: maps merge key by key, lists and plain values are replaced. With no report in reach it is the user file alone; with neither, `{}`.
- **Precedence:** the plugin's built-in defaults, then the user file, then the report section, then flags. Decode the merged section over your defaults, then parse flags.
