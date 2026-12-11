#!/usr/bin/env bash
# Exercise both Linux archives and both installation paths without publishing.
set -euo pipefail
root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)
cd "$root"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# Snapshot builds bypass the tag and SDK guards; a mismatched tag must fail
# before any tag is looked up.
(
	# shellcheck source=/dev/null
	source .chainkit/package.sh
	package_validate v999999999.0.0 999999999.0.0 1
	if package_validate v999999999.0.0 999999999.0.0 0 2>/dev/null; then
		echo "mismatched release tag was accepted" >&2
		exit 1
	fi
)

scripts/release.sh --snapshot --output "$tmp/one"
# Archive bytes must not depend on the caller's umask.
(umask 077; scripts/release.sh --snapshot --output "$tmp/two")
for name in SHA256SUMS report_snapshot_linux_amd64.tar.gz report_snapshot_linux_arm64.tar.gz; do
	cmp "$tmp/one/$name" "$tmp/two/$name"
done
if find "$tmp/one" -maxdepth 1 -type f -printf '%f\n' | grep -Eq 'darwin|windows|zip$'; then
	echo "non-Linux archive was built" >&2
	exit 1
fi
(cd "$tmp/one" && sha256sum -c SHA256SUMS)
for arch in amd64 arm64; do
	tar -tzf "$tmp/one/report_snapshot_linux_$arch.tar.gz" >"$tmp/contents"
	for entry in report install.sh .chainkit/package.sh README.md LICENSE \
		schema/report.schema.json schema/finding.schema.json; do
		grep -Fx "report_snapshot_linux_$arch/$entry" "$tmp/contents" >/dev/null
	done
done

arch=$(go env GOARCH)
case $arch in amd64 | arm64) ;; *) echo "unsupported test architecture: $arch" >&2; exit 1 ;; esac
mkdir -p "$tmp/unpacked"
tar -xzf "$tmp/one/report_snapshot_linux_$arch.tar.gz" -C "$tmp/unpacked"
archive="$tmp/unpacked/report_snapshot_linux_$arch"
bash "$archive/install.sh" --bin-dir "$tmp/archive-bin"
got=$("$tmp/archive-bin/report" version --json)
case $got in *'"version":"snapshot"'*) ;; *) echo "archive report: unexpected version: $got" >&2; exit 1 ;; esac
case $("$tmp/archive-bin/report" --describe) in
*'"version":"snapshot"'*) ;;
*) echo "archive report --describe does not report snapshot" >&2; exit 1 ;;
esac

# Keep the old positional destination form working.
scripts/install.sh "$tmp/source-bin"
expected=$(git describe --tags --always --dirty --match 'v*' 2>/dev/null || echo dev)
expected=${expected#v}
got=$("$tmp/source-bin/report" version --json)
case $got in *"\"version\":\"$expected\""*) ;; *) echo "source report: expected $expected, got $got" >&2; exit 1 ;; esac
desc=$("$tmp/source-bin/report" --describe | sed -n 's/.*"version":"\([^"]*\)".*/\1/p')
[ "$desc" = "$expected" ] || { echo "source report --describe: $desc, want $expected" >&2; exit 1; }
