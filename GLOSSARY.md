# report

report is a pentest report engine: its core defines and enforces the report format.

Words shared with other tools are in the [shared glossary](../chainkit/docs/glossary.md).

## Report

A report may be version-controlled by whoever owns it, but report never requires
that. report's revs fingerprint findings, pages, scope rows and the report config.

**Report root**:
The top folder of a report, the one that holds `report.yaml`.
_Avoid_: report dir, base dir

**Report config**:
The `report.yaml` file at the report root: format version, severity levels, required sections, the fixed sections' headings, page order, required pages, rule levels, and each plugin's settings.
_Avoid_: settings (alone), report.toml

**Plugin settings**:
A plugin's own section of the report config, under `x-<plugin>`. The core keeps and edits it but never reads it or passes it on.
_Avoid_: plugin config file, `.report-plugins.yaml`

**Format version**:
The `format` number in the report config, telling report which version of the report format a folder follows.
_Avoid_: schema version (that numbers the record schemas)

## Findings

report stores each finding as one markdown file with YAML frontmatter. A
validation problem identifies a broken report rule and its file and, when
known, line.

**Evidence**:
A file of any type inside the report that backs a finding or page. It is listed in the owner's frontmatter, linked from its text, or both.
_Avoid_: report asset (that is evidence as an assembled report gives it), attachment

**Listed evidence**:
Evidence named in a finding's or page's `evidence` list: shown beside the text, like an attachment.
_Avoid_: attached evidence

**Linked evidence**:
Evidence cited by a link in a finding's or page's text. Its caption is the link's text.
_Avoid_: embedded evidence, inline evidence

**Orphan evidence**:
A file in an evidence folder, `findings/evidence/` or `pages/evidence/`, that no finding or page lists or links to.
_Avoid_: unused asset, stray file, dangling evidence

**Finding ID**:
A finding's permanent name, `F-` and a number, cited by clients and retests.
_Avoid_: finding number, ref

**Page ID**:
A page's permanent name, `P-` and a number. Its title is what readers see.
_Avoid_: page key, slug

**Range row**:
A scope row whose host is a CIDR or `*.domain`, covering many hosts; a target on it may name a host inside it. Every other scope row covers one item, named by an address, a name or any text.
_Avoid_: subnet row, wildcard entry

**Section key**:
The name records give a finding's section: a fixed section's key (`poc`), or a custom section's heading as written.
_Avoid_: section ID, section name

**Fixed section**:
One of the three sections report knows by key: `description`, `remediation`, `poc`. A report may rename its heading in the report config; records always carry the key.
_Avoid_: standard section, built-in section

**Required section**:
A section every finding must have and fill in, listed in the report config; by default description, remediation and proof of concept.
_Avoid_: mandatory field, template section

**Severity level**:
One of the levels listed in the report config, most severe first; the list is both the sort order and the only allowed values.
_Avoid_: rating, risk, priority

**Summary**:
The number of findings at each severity level, computed when a report is assembled.
_Avoid_: stats, totals

## Core and plugins

**Core**:
The `report` binary and its built-in commands, which only define and enforce the report format.
_Avoid_: engine (alone), server

**Command**:
Anything `report <name>` runs: a built-in or a plugin. Most are a noun (`finding`, `page`, `scope`, `evidence`, `config`) taking an action (`get`, `add`, `remove`, `set`, `unset`).
_Avoid_: verb, module, subcommand (that is the action)

**Plugin**:
A separate `report-<command>` program, in any language, that follows the plugin protocol and does anything beyond the format: parsing, rendering, knowledge base, detection. A backend it runs knows nothing of report.
_Avoid_: extension, addon, module

**Stock plugin**:
A plugin shipped in report-plugins. It reads the report only through the core and never parses report files itself.
_Avoid_: official plugin, built-in plugin (built-ins are commands)

**Community plugin**:
A third-party plugin vouched for as trusted, held to the same rules as a stock plugin.
_Avoid_: external plugin, contrib

**Local plugin**:
A plugin a user keeps for themselves; the protocol binds it, but it may read report files any way it likes.
_Avoid_: private plugin, custom plugin

**Checker**:
A plugin that emits problems under its own rule names, located at file lines the core gives it.
_Avoid_: linter, validator (that is `report validate`)

**Finding lines**:
Where a finding sits on disk, as the core reports it: its file's absolute path, and the lines its frontmatter keys and sections are on.
_Avoid_: positions, offsets, source map
