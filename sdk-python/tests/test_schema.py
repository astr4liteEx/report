"""Checks that each published JSON Schema in ../schema names exactly the members the Python type
declares, and requires exactly the ones it always writes, so the two can't drift apart."""

from __future__ import annotations

import dataclasses
import json
import unittest
from pathlib import Path
from typing import Any

import report_sdk as sdk

SCHEMAS = Path(__file__).resolve().parents[2] / "schema"

SHARED = {"problem.schema.json", "command.schema.json", "version.schema.json"}


def schema_path(file: str) -> Path | None:
    """The shared base-kind schemas live in chainkit; report keeps only its own."""
    if file not in SHARED:
        return SCHEMAS / file
    root = Path(__file__).resolve().parents[2]
    for rel in ("../chainkit/schema", "../../chainkit/schema", "../../../../../chainkit/schema"):
        path = (root / rel / file).resolve()
        if path.exists():
            return path
    return None


VERSION_SCHEMAS: list[tuple[str, type[sdk.Wire]]] = [
    ("finding.schema.json", sdk.Finding),
    ("page.schema.json", sdk.Page),
    ("scope.schema.json", sdk.ScopeRow),
    ("config.schema.json", sdk.Config),
    ("evidence.schema.json", sdk.Evidence),
    ("report.schema.json", sdk.Report),
    ("location.schema.json", sdk.Location),
    ("problem.schema.json", sdk.Problem),
    ("command.schema.json", sdk.Command),
    ("version.schema.json", sdk.Version),
]


CHECKS: list[tuple[str, list[str], type[sdk.Wire]]] = [
    ("finding.schema.json", [], sdk.Finding),
    ("finding.schema.json", ["$defs", "target"], sdk.Target),
    ("finding.schema.json", ["$defs", "lines"], sdk.Lines),
    ("finding.schema.json", ["$defs", "sectionLines"], sdk.SectionLines),
    ("finding.schema.json", ["$defs", "position"], sdk.Position),
    ("finding.schema.json", ["$defs", "asset"], sdk.Asset),
    ("page.schema.json", [], sdk.Page),
    ("scope.schema.json", [], sdk.ScopeRow),
    ("config.schema.json", [], sdk.Config),
    ("evidence.schema.json", [], sdk.Evidence),
    ("problem.schema.json", [], sdk.Problem),
    ("report.schema.json", [], sdk.Report),
    ("report.schema.json", ["$defs", "section"], sdk.Section),
    ("location.schema.json", [], sdk.Location),
    ("version.schema.json", [], sdk.Version),
    ("command.schema.json", [], sdk.Command),
    ("command.schema.json", ["$defs", "description"], sdk.Description),
    ("command.schema.json", ["$defs", "requires"], sdk.Requires),
    ("command.schema.json", ["$defs", "range"], sdk.Range),
    ("command.schema.json", ["$defs", "schemas"], sdk.Schemas),
]


class SchemasMatchTypes(unittest.TestCase):
    def test_schemas_match_types(self) -> None:
        if not SCHEMAS.exists() or schema_path("problem.schema.json") is None:
            self.skipTest("needs the report and chainkit repositories' schema folders")
        for file, path, cls in CHECKS:
            with self.subTest(f"{file} {path}"):
                where = schema_path(file)
                assert where is not None
                node: Any = json.loads(where.read_text(encoding="utf-8"))
                for key in path:
                    node = node[key]
                fields = [f for f in dataclasses.fields(cls) if f.name != "extra"]
                properties = dict(node["properties"])
                if file in SHARED and path == ["$defs", "requires"]:
                    # The shared schema names the rejected legacy member to forbid it;
                    # the Python type keeps unknown members in extra instead.
                    properties.pop("schema_version", None)
                self.assertEqual(sorted(f.name for f in fields), sorted(properties))
                required = sorted(f.name for f in fields if f.metadata.get("required"))
                if file not in SHARED:
                    self.assertEqual(required, sorted(node.get("required", [])))
                self.assertIs(node["additionalProperties"], True, "records pass through unknown members")
                # An empty value writes exactly the required members. The shared base
                # kinds are checked in chainkit, where zero values follow Go's rules.
                if file not in SHARED:
                    self.assertEqual(sorted(cls().to_dict()), required)

    def test_version_defaults_match_schema_consts(self) -> None:
        """S18: the Python defaults agree with every published schema const."""
        if not SCHEMAS.exists() or schema_path("problem.schema.json") is None:
            self.skipTest("needs the report and chainkit repositories' schema folders")
        for file, cls in VERSION_SCHEMAS:
            with self.subTest(file):
                where = schema_path(file)
                assert where is not None
                node: Any = json.loads(where.read_text(encoding="utf-8"))
                const = node["properties"]["schema_version"]["const"]
                field = next(f for f in dataclasses.fields(cls) if f.name == "schema_version")
                self.assertEqual(field.default, const, f"{cls.__name__}.schema_version")


if __name__ == "__main__":
    unittest.main()
