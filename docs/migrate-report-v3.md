# Migrating a known legacy report v3 capture

This is a one-off, offline migration, not automatic detection. Do not feed an
unidentified capture to it. Missing `schema_version` means version 1 under the
new protocol; neither that absence nor an isolated `3` proves legacy origin.
Quarantine ambiguous inputs rather than guessing.

The tool currently supports only an attested capture from report source commit
`533da4e98c411f68408b95becdd398df80a444fc`, whose legacy tool-wide schema
version was 3. A build identifier or hash in a manifest is **not** proof on
its own: the operator must establish the producer, exact build, capture bytes
and origin of each record from trusted external evidence. Only add support for
another build after reviewing its implementation, schemas and emitted kinds.

## Prepare the manifest

Keep the original capture read-only. Compute its SHA-256 and provide a separate
JSON manifest (see the synthetic example under
`internal/legacyv3/testdata/captures/`). Identify every nonblank physical line:

- `"origin":"report"` attests that report built this record itself, rather than
  forwarding one from stdin or an extension. It may be a known report kind or a
  `problem`, `command` or `version` emitted by report. A `command` describing an
  extension is an report-created listing record; the extension's output is not.
- `"origin":"unchanged"` is only for another, unknown kind. Its JSON text is
  preserved. Known kinds with uncertain or non-report origin are refused; separate
  or quarantine them and use a migration appropriate to their producer.

For an extension `command` with legacy `requires.schema_version`, review the
extension's actual dependencies, not just its former tool-wide range. Add a
nonempty `review` explaining that assessment and `schema_versions`, a map of
the required kinds to inclusive `{min,max}` ranges. Either bound may be absent;
an empty map asserts that none are required. This is a human attestation, not a
mechanical translation. Unknown bounds or an unreviewed requirement are refused.
Other requirement members are retained, including ones that make compatibility
unknown under the shared protocol.

## Run

Use the phase-2 chainkit checkout's `schema/` directory, containing the
reviewed `command`, `problem` and `version` schemas:

```sh
go run ./cmd/report-migrate-v3 \
  --input /safe/original.jsonl \
  --manifest /safe/capture-manifest.json \
  --shared-schemas /path/to/chainkit/schema \
  --output /safe/migrated.jsonl
```

The output must not already exist. The tool checks the exact capture digest,
validates before producing a file, and publishes a new private file without
overwriting anything, including the input. It requires the exact reviewed
shared schema bytes; a changed schema must be reviewed and the pinned hashes
updated before migration. The capture limit is 64 MiB, each line at most
16 MiB, and the manifest at most 8 MiB. Blank lines are skipped and CRLF input
is accepted; output uses LF.

For attested report records, the tool validates against the frozen legacy schemas.
It stamps only report-owned kinds, including a report's scope, findings and pages,
and a finding target's scope row. It never descends into unknown fields.
It converts `problem.command` from the legacy subcommand to the originating
tool `report`, retaining a present old value as `x-report-legacy-command`. It maps
`command.source` from `plugin` to `extension` and the legacy `writer` role to
`sink`. Reviewed per-kind requirements replace the old tool-wide requirement,
which is kept in `x-report-legacy-schema-version`. It replaces the old version
record's tool-wide `3` with its own version 1 and a reviewed per-kind output
map. These converted shared records must validate against the pinned chainkit
schemas. Preservation-field collisions and missing required information are
errors, not reasons to overwrite or invent values.

The historical schemas under `internal/legacyv3/schema/legacy-v3/` are frozen
inputs to this migration, not current published definitions. The shared-schema
copies under `testdata/` are fixed test fixtures; the migration reads the actual
reviewed chainkit schemas supplied at runtime.

The `synthetic` fixture and manifest are illustrative, not evidence about a
real capture. `report-finding-get.jsonl` was captured with `report finding get --json
--report testdata/fixture` from the tracked legacy source at the supported
commit; the only untracked files when it was built were this migration's new
files. It contains only the repository's invented report fixture.
