"""An example plugin using every helper, run against report built from this repository. Outside it
(the package on its own, or without Go) these tests skip."""

from __future__ import annotations

import io
import os
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path
from typing import IO
from unittest import mock

import report_sdk as sdk

REPO = Path(__file__).resolve().parents[2]
_tmp = tempfile.TemporaryDirectory(prefix="report-sdk-test-")
_report: Path | None = None


def setUpModule() -> None:
    global _report
    if not (REPO / "cmd" / "report").exists() or shutil.which("go") is None:
        return
    out = Path(_tmp.name) / "report"
    subprocess.run(
        ["go", "build", "-o", str(out), "./cmd/report"], cwd=REPO, check=True, env={**os.environ, "GOWORK": ""}
    )
    _report = out


def tearDownModule() -> None:
    _tmp.cleanup()


def work(args: list[str], stdin: IO[bytes], stdout: IO[bytes], stderr: IO[str]) -> int:
    """Tags each finding record on stdin with x-tag-label, from its settings (default
    "triaged"), and ends with a warning counting the report's scope rows."""
    try:
        settings = sdk.settings("tag", {"label": "triaged"})
    except sdk.Error as e:
        print(f"report-tag: {e}", file=stderr)
        return 1
    upstream_error = False
    for item in sdk.records(stdin):
        if isinstance(item, sdk.LineError):
            print(f"report-tag: -:{item.line}: {item.reason}", file=stderr)
            return 1
        raw = item.raw
        if item.kind == sdk.KIND_FINDING:
            raw = sdk.set_member(raw, "x-tag-label", settings["label"])
        stdout.write(raw + b"\n")
        if item.kind == sdk.KIND_PROBLEM:
            upstream_error |= sdk.Problem.from_json(item.raw).is_error()
    if upstream_error:
        return 1
    res = sdk.call("scope", "get", timeout=30)
    if res.code != 0:
        print(f"report-tag: {res.stderr}", file=stderr)
        return 1
    sdk.emit(stdout, sdk.Problem(path=".", rule="tag", level=sdk.WARNING, message=f"{len(res.records)} scope rows"))
    return 0


TAG = sdk.Plugin(
    sdk.Description(
        summary="Tag findings with a label",
        usage="report tag < findings.jsonl",
        input="records",
        output="records",
        roles=[sdk.ROLE_FILTER],
        requires=sdk.Requires(schema_versions={"finding": sdk.Range(min=3, max=3)}),
        schemas=sdk.Schemas(finding={"x-tag-label": {"type": "string"}}),
    ),
    work,
    lambda args, word: ["--label\tthe label to set"],
)


class Example(unittest.TestCase):
    def setUp(self) -> None:
        if _report is None:
            self.skipTest("needs the report repository and Go")
        self.dir = Path(tempfile.mkdtemp(dir=_tmp.name)) / "r"
        shutil.copytree(REPO / "testdata" / "fixture", self.dir)
        env = mock.patch.dict(os.environ, {"REPORT_BIN": str(_report), "REPORT_REPORT_DIR": str(self.dir)})
        env.start()
        self.addCleanup(env.stop)

    def report(self, *args: str) -> None:
        assert _report is not None
        subprocess.run([str(_report), "--report", str(self.dir), *args], check=True, capture_output=True)

    def run_tag(self, stdin: bytes, *args: str) -> tuple[int, bytes, str]:
        out, err = io.BytesIO(), io.StringIO()
        code = sdk.run(TAG, list(args), io.BytesIO(stdin), out, err)
        return code, out.getvalue(), err.getvalue()

    def test_example_plugin(self) -> None:
        self.report("config", "set", "x-tag.label", "verified")
        code, out, err = self.run_tag(b'{"kind":"finding","id":"F-001"}\n{"kind":"note"}\n')
        want = (
            b'{"kind":"finding","id":"F-001","x-tag-label":"verified"}\n{"kind":"note"}\n'
            b'{"kind":"problem","schema_version":1,"path":".","rule":"tag","level":"warning","message":"3 scope rows"}\n'
        )
        self.assertEqual((code, out), (0, want), err)

    def test_passes_an_upstream_error_through(self) -> None:
        first = b'{"kind":"problem","path":"x","rule":"r","level":"error","message":"m"}\n'
        code, out, _ = self.run_tag(first + b'{"kind":"finding","id":"F-001"}\n')
        want = first + b'{"kind":"finding","id":"F-001","x-tag-label":"triaged"}\n'
        self.assertEqual((code, out), (1, want))

    def test_null_settings_keep_the_defaults(self) -> None:
        self.report("config", "set", "x-tag", "null")
        _, out, err = self.run_tag(b'{"kind":"finding","id":"F-001"}\n')
        self.assertIn(b'"x-tag-label":"triaged"', out, err)

    def test_call_stale(self) -> None:
        res = sdk.call("finding", "set", "--if-rev", "0000", "F-001", "title", "New")
        self.assertEqual((res.code, res.stale(), len(res.problems())), (1, True, 1), res)

    def test_call_feeds_stdin(self) -> None:
        res = sdk.call("validate", "-", stdin='{"kind":"note"}\n')
        self.assertEqual((res.code, len(res.records)), (0, 1), res)

    def test_call_times_out(self) -> None:
        hang = Path(_tmp.name) / "report-hang"
        hang.write_text("#!/bin/sh\nexec sleep 30\n")
        hang.chmod(0o755)
        with mock.patch.dict(os.environ, {"REPORT_BIN": str(hang)}), self.assertRaises(subprocess.TimeoutExpired):
            sdk.call("scope", "get", timeout=0.2)

    def test_main_as_a_process(self) -> None:
        """The plugin run as a real program, through report, as users run it."""
        bindir = Path(tempfile.mkdtemp(dir=_tmp.name))
        script = bindir / "report-tag"
        src = REPO / "sdk-python" / "src"
        script.write_text(
            f"#!{sys.executable}\nimport sys\nsys.path.insert(0, {str(src)!r}); sys.path.insert(0, {str(Path(__file__).parent)!r})\n"
            "import report_sdk, test_example\nreport_sdk.main(test_example.TAG)\n"
        )
        script.chmod(0o755)
        assert _report is not None
        env = {**os.environ, "PATH": f"{bindir}{os.pathsep}{os.environ['PATH']}"}
        env.pop("REPORT_BIN")
        env.pop("REPORT_REPORT_DIR")
        help_ = subprocess.run([str(_report), "help", "--json"], env=env, cwd=self.dir, capture_output=True, check=True)
        self.assertIn(b'"name":"tag","source":"extension"', help_.stdout)
        got = subprocess.run(
            [str(_report), "tag"],
            input=b'{"kind":"finding","id":"F-001"}\n',
            env=env,
            cwd=self.dir,
            capture_output=True,
        )
        self.assertEqual(got.returncode, 0, got.stderr)
        self.assertTrue(got.stdout.startswith(b'{"kind":"finding","id":"F-001","x-tag-label":"triaged"}\n'), got.stdout)


if __name__ == "__main__":
    unittest.main()
