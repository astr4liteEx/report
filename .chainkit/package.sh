# shellcheck shell=bash
# Sourced by chainkit's shared release and install scripts.
# shellcheck disable=SC2034
package_name=report
# shellcheck disable=SC2034
package_builds=("report=./cmd/report")
# shellcheck disable=SC2034
package_version_var=main.version
# Release archives and binaries use the version without a leading v.
# shellcheck disable=SC2034
package_strip_v=1
# shellcheck disable=SC2034
package_files=("README.md=README.md" "LICENSE=LICENSE" "schema=schema")

package_validate() {
	local tag=$1 version=$2 snapshot=$3 sdk=github.com/astr4liteEx/report/sdk
	[ "$snapshot" = 1 ] && return 0
	if [[ $tag != v* ]]; then
		echo "release.sh: report tags start with v: $tag" >&2
		return 1
	fi
	# go install …/cmd/report@$tag builds against the SDK go.mod requires, so
	# that must be this release's SDK, tagged sdk/$tag on this commit.
	if ! grep -q "^[[:space:]]*$sdk $tag\$" go.mod; then
		echo "release.sh: go.mod must require $sdk $tag" >&2
		return 1
	fi
	if ! grep -q "^replace $sdk $tag => ./sdk\$" go.work; then
		echo "release.sh: go.work must replace $sdk $tag" >&2
		return 1
	fi
	if [ "$(git rev-parse -q --verify "refs/tags/sdk/$tag^{commit}")" != "$(git rev-parse HEAD)" ]; then
		echo "release.sh: tag sdk/$tag must be on HEAD too" >&2
		return 1
	fi
	# The Python SDK carries report's version too, without the v.
	version=${tag#v}
	if ! grep -q "^version = \"$version\"\$" sdk-python/pyproject.toml; then
		echo "release.sh: sdk-python/pyproject.toml must say version = \"$version\"" >&2
		return 1
	fi
	if ! grep -q "^__version__ = \"$version\"\$" sdk-python/src/report_sdk/__init__.py; then
		echo "release.sh: sdk-python/src/report_sdk/__init__.py must say __version__ = \"$version\"" >&2
		return 1
	fi
	return 0
}

package_stage() {
	local stage=$1
	# Directories are not data; keep their modes independent of the caller's umask.
	find "$stage" -type d -exec chmod 755 {} +
}
