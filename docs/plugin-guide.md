# Building an report plugin

Steps for building or changing an report plugin, in any language. The rules a plugin follows are in [`docs/plugin-protocol.md`](plugin-protocol.md); read it first and keep it open, since every step below applies it. Record shapes are in [`schema/`](../schema).

The linked shared protocol is the target for the rebuild. The existing report
implementation and SDKs may not yet meet every rule.

## 1. Place the plugin

Decide what the plugin is, since that decides which protocol sections bind it:

- **Source**: produces records from outside input (a scanner parser). Writes `finding` records; never needs stdin from report. It doesn't know the report's scope, so each target gets a `host` (and `port`, `protocol`) and no `scope`; `report scope match` attributes them.
- **Filter**: reads records on stdin, writes records on stdout (scoring, redaction). Pass-through rules apply.
- **Sink**: consumes records and changes a store, service or file through the owning tool.
- **Renderer**: reads records such as `$REPORT_BIN assemble` and writes a document to a given place. `assemble` starts with the `report` record but may follow it with warning `problem` records; read every record, take the `report` one, and pass or ignore warnings rather than treating one as the report. `assemble --check` refuses an error-level report with problems and exit 1, no report record; otherwise it prints the default stream and a summary of what a renderer would get. Checks `schema_version`. Records key sections by fixed key (`remediation`), not heading; a renderer printing headings takes this report's from the report record's `sections`, so it needs only stdin, after a redaction filter too.
- **Checker**: emits `problem` records under its own rule names, each with `command` set to its own name, located with `$REPORT_BIN finding get --json --lines`, which also gives each finding file's absolute path (`lines.file`) for loading the whole file.

Done when the plugin has a command name that is not an report built-in (`report help --json | jq -r 'select(.source=="builtin").name'` lists them) and a one-line summary.

## 2. Write `--describe`

Print the description object and exit 0, before any other work. Declare `input` and `output` (`records`, or a data type like `xml/nessus`; see the protocol's `--describe` section; `"output":"records"` also has report show the plugin's records as tables on a terminal, so draw none yourself), reusing names other plugins already use for the same data (`report help --json | jq -r '.input, .output'`). Declare `roles` too, so tools find the plugin by what it is: `checker`, `filter`, `converter`, `sink` or `renderer` as appropriate; declare only roles whose promise the shared protocol defines and that it keeps every run. If the plugin writes `x-<command>-…` keys, columns or record kinds, or reads settings from `x-<command>` in `report.yaml`, declare a schema for each under `schemas` (the protocol's `schemas` section), so `report validate` checks them. Declare `requires` with the schema versions and report formats it handles. Done when `report-<command> --describe | jq -e .summary` prints the summary and exits 0.

## 3. Write the work

Read and write records as the protocol's Records section says; reach the report only through `$REPORT_BIN` (falling back to `report`). Done when every record kind the plugin reads or writes has been checked against its schema, member by member. If the plugin has settings, read them as the protocol's Settings section says: read them merged with `$REPORT_BIN config get --merged x-<plugin>`, over the plugin's defaults, then parse flags.

## 4. Prove it

Run every check; the plugin is done when all pass:

- [ ] `--describe` answers within 2 seconds, with no other effect.
- [ ] A malformed input line gives one stderr line with its line number and exit 1, and the other records still come out.
- [ ] A record of a kind the plugin doesn't handle comes out byte-identical (filters).
- [ ] An unknown member on a record the plugin changes survives (filters).
- [ ] The plugin works with no `REPORT_*` variable set.
- [ ] Findings it writes go into a scratch copy of a report with `report finding add`, and `report validate` on that copy reports no new errors (sources).
- [ ] With the plugin on `PATH`, `report help` lists it with `source` `extension`, its summary, IO and roles, not shadowed, and `report <command>` runs it.
- [ ] It reads the report only through report: no parsing of finding files, `report.yaml` or `scope.csv` (stock and community plugins). Loading a whole finding file read-only at the path report gives, to lint or scan it, is allowed. If it can't do its job without that, stop and file a feature request for report instead (the protocol's "Ask, don't re-derive").

## Go plugins

The [`sdk`](../sdk) module (`go get github.com/astr4liteEx/report/sdk@latest`, standard library only) implements the protocol; use it instead of re-deriving the rules:

| Need | Use |
| --- | --- |
| `main` | `func main() { sdk.Main(plugin) }`, with `plugin` an `sdk.Plugin{Description, Run, Complete}` |
| `--describe`, `--help`, `__complete` | Answered by `sdk.Run` without calling `Run`; `Complete(args, word)` gives completion candidates (`value` or `value\tdescription`), and without it the shell completes file names |
| Tests | `sdk.Run(plugin, args, stdin, stdout, stderr)`, in-process |
| Reading a stream | `sdk.Records(stdin)`: yields each record's `Kind`, original bytes and line number, and a `*sdk.LineError` per malformed line. The current `sdk.StopAtError()` stops at the first error-level problem with `sdk.ErrStopped`; by itself it does not meet the target protocol's read-to-end and pass-through rules (P3.3–P3.4). |
| Writing a record | `sdk.Emit(stdout, v)`: one deterministic JSON line |
| Typed records | `sdk.Finding`, `sdk.Page`, `sdk.ScopeRow`, `sdk.Config`, `sdk.Evidence`, `sdk.Problem`, `sdk.Report` (its findings and pages are `Finding` and `Page`, with `Assets`; each `Target` has its scope `Row`; `Section` is a heading), `sdk.Lines` (one shape for every `--lines`), `sdk.Command` (a `Description` with a name), `sdk.Location`, `sdk.VersionInfo`; every record type has `RecordKind()` and the `Kind…` constants name them, so `sdk.Emit` fills an empty `kind`; unknown members ride in `Extra` |
| Changing one member | `sdk.SetMember(raw, name, value)`: the other members keep their bytes |
| Settings | `sdk.Settings("<command>", &settings)` over the defaults already in `settings`, then parse flags |
| Calling report | `sdk.Call(ctx, stdin, "finding", "get")`: the records, exit code and stderr; `Problems()` and `Stale()` (a write refused with rule `rev`: read again). A program that starts report itself uses `sdk.Caller{Bin, Dir, Env, ProcessGroup}.Call`; `ProcessGroup` kills what report started when `ctx` is done, and isn't for plugins, since Ctrl-C no longer reaches that report |

Cleanup goes in `Plugin.Run`: `sdk.Main` exits when `Run` returns.

## Python plugins

The [Python](../sdk-python) package (`report-sdk`) gives the same helpers under Python's names: `main` and `run` for the entry point, `records` for reading a stream, `emit`, `set_member`, typed records, `settings`, and `call` into report, with the binary, folder, environment and process group a program that starts report itself chooses. Its README has the table for the language. The package uses only the standard library.

Both SDKs run the shared conformance cases in [`testdata/sdk`](../testdata/sdk), so they read and write records the same way. An SDK for another language should run them too.
