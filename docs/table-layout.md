# The six-column inventory table

report owns the layout of the inventory table that findings carry in the
section **Outdated and unsupported**. That means the section name, the six
columns and their order, how each cell falls back when a value is missing, and
the escaping of a `|` in a cell. A producer emits neutral rows and its standing
prose; it does not own the Markdown.

The layout is declarative: `internal/table` holds one `Layout` with a section
and a list of `Column` values (heading plus cell reader), and `Render` applies
it to a list of rows. The command that uses it is `report finding table`.

## The neutral input

`report finding table` reads finding records on stdin. A record that carries an
`x-table` object is a finding whose layout report should write:

```json
{
  "kind": "finding",
  "title": "Outdated or unsupported software",
  "severity": "high",
  "sections": {
    "description": "The standing description.",
    "remediation": "The standing remediation."
  },
  "x-kb": {"id": "kb_01...", "slug": "outdated-software"},
  "x-table": {
    "schema_version": 1,
    "rows": [
      {
        "kind": "inventory-summary",
        "finding": "software",
        "product": "Example Reader",
        "version": "1.4.0",
        "cves": {"total": 2, "top": [{"id": "CVE-2099-0001"}]},
        "unsupported": "yes",
        "support": {"ends": "2099-01-31"},
        "targets": [{"hostname": "app.example.test"}]
      }
    ]
  }
}
```

The command writes the section, derives the finding's `targets` from the rows,
removes `x-table`, and keeps every other member, including the prose, `x-kb`
and `x-extras`. A record without `x-table`, and every record that is not a
finding, passes through unchanged and in order. A row the layout cannot read
(for example `targets` that is not an array, or a port that is not a number)
is a `table` error problem at the record's line; that finding is not written
and the other records on the stream are. Two runs give the same bytes.

`x-table` is a schema-versioned bridge, not a report record kind. Report owns
version 1; an unknown version or a malformed object is refused the same way.

## The six columns

| Column | Read from the row | Fallback |
| --- | --- | --- |
| Software | `product`, then `software`, then `name` | `—` |
| Version | `version` | `—` |
| CVEs | `cves.total` and `cves.top[].id`/`cves.ids`/`cves.id`, plus `cves.known_exploited` | `None` |
| Unsupported | `unsupported` (`yes`/`true`, `no`/`false`, `unless-extended`, `unknown`) | `Unknown` |
| EoL Date | `support.ends`, then `support.extended_ends`, then `eol`, `eol_date`, `ends`, `support_end` | `—` |
| Affected assets | every host in `targets`, `assets` or `affected_assets`, once each | `—` |

A CVEs cell reads a total (`2 total`), the top IDs (`CVE-…, CVE-…`), and known
exploited IDs, joining them as the former knowledgebase emit did. A cell escapes
`|` as `\|` so the Markdown stays one table. An empty row list still writes the
header and separator, with no partial row.

A target may be a host string or an object with `hostname`, `host`, `fqdn`,
`name`, `ip`, `address`, `ips` (first entry), `asset_id` or `id`, plus an optional
numeric `port` and a `tcp`/`udp` `protocol`. Targets are deduplicated by host,
port and protocol; a zero port is absent.

## The assetlist summary contract

The row shape is `assetlist summary`'s `inventory-summary` record. The members
in the table above are the contract report reads; the six typed values
(`product`, `version`, `cves`, `unsupported`, `support`/`eol_date`, `targets`)
stay typed so a renderer or redactor can mask a CVE or an asset by member rather
than parse display text. assetlist's
`docs/summary.md` states the same mapping and
its `internal/app/report_output_test.go` checks the member shapes and stable
output. report adds no SQL and no assetlist dependency: it reads the neutral
records.

## Compatibility

knowledgebase's `table` emit still writes the same Markdown into
`sections["Outdated and unsupported"]`, and remains the compatibility shim until
the new path is proven byte-identical on fixture rows and the four report
findings. The neutral path is:

```sh
assetlist summary |
  knowledgebase match --type report-finding --emit table-rows --require-all |
  report finding table |
  report scope match |
  report finding add
```

knowledgebase's `table-rows` emit supplies the prose and `x-table` rows; report
supplies the layout. Do not add a second Markdown layout to a producer. When the
parity tests and the four findings agree, the shim can be removed in a later
step; this step keeps it.
