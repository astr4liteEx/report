#!/usr/bin/env bash
# check.sh runs every check CI runs: vet, staticcheck, race tests, the
# Python SDK's lints and tests, govulncheck, and a smoke test of the
# static release binary. CI calls only this script, so running it
# locally is running CI.
set -euo pipefail
cd "$(dirname "$0")/.."

# The tools are pinned in the separate tools module; go tool -n builds
# each one (cached) and prints its path. The tools module is not in the
# workspace, so the lookups run with GOWORK=off.
staticcheck=$(GOWORK=off go -C tools tool -n staticcheck)
govulncheck=$(GOWORK=off go -C tools tool -n govulncheck)

# report and the SDK are two modules in one workspace (go.work); check both.
pkgs=(./... ./sdk/...)
echo "== go vet"
go vet "${pkgs[@]}"
echo "== staticcheck"
"$staticcheck" "${pkgs[@]}"
echo "== go test -race"
go test -race "${pkgs[@]}"
echo "== the SDK on its own, as plugins get it"
(cd sdk && GOWORK=off go vet ./... && GOWORK=off go test ./...)

# The Python SDK runs the shared conformance cases in testdata/sdk,
# checks its types against schema/, and tests an example plugin against
# report built from this checkout.
echo "== the Python SDK"
# ruff and mypy are pinned here and run through uv (CI installs it).
(cd sdk-python &&
	uvx ruff@0.14.0 check src tests &&
	uvx ruff@0.14.0 format --check src tests &&
	MYPYPATH=src uvx mypy@1.18.2 --strict --python-version 3.10 src/report_sdk tests &&
	PYTHONPATH=src python3 -m unittest discover -s tests)
echo "== govulncheck"
"$govulncheck" "${pkgs[@]}"

echo "== smoke test of the static binary"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=smoke" -o "$tmp/report" ./cmd/report

got=$("$tmp/report" version --json)
want='{"kind":"version","version":"smoke","schema_versions":{"command":1,"config":3,"evidence":3,"finding":3,"location":3,"page":3,"problem":1,"report":3,"scope":3,"version":1},"format":2,"schema_version":1}'
if [ "$got" != "$want" ]; then
	echo "report version --json: got $got, want $want" >&2
	exit 1
fi

# The fixture has one planted problem: a finding citing scope ID S-99.
code=0
got=$("$tmp/report" validate --report testdata/fixture) || code=$?
got=$(printf '%s\n' "$got" | sed 's/,"rev":"[0-9a-f]*"//') # the file's rev changes with its bytes
want='{"kind":"problem","path":"findings/tls-weak.md","line":5,"rule":"scopeIDsExist","level":"error","message":"S-99 is not in scope.csv","command":"validate","schema_version":1}'
if [ "$code" != 1 ] || [ "$got" != "$want" ]; then
	echo "report validate on the fixture: exit $code, output $got; want exit 1 and only the planted S-99 problem" >&2
	exit 1
fi

echo "== conformance"
runner=${CHAINKIT_CONFORMANCE:-../chainkit/conformance/conformance.py}
if [ ! -f "$runner" ]; then
	echo "chainkit conformance runner not found; set CHAINKIT_CONFORMANCE" >&2
	exit 2
fi
python3 "$runner" "$tmp/report" --spec "${runner%/*}/specs/report.json" --allow-blocked

echo "== packaging"
scripts/test-packaging.sh
echo "all checks passed"
