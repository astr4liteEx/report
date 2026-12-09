# shellcheck shell=bash
# Sourced by chainkit's shared release and install scripts.
# shellcheck disable=SC2034
package_name=rpt
# shellcheck disable=SC2034
package_builds=("rpt=./cmd/rpt")
# shellcheck disable=SC2034
package_version_var=main.version
# rpt versions keep their v prefix; the archives and `rpt version` use it.
# shellcheck disable=SC2034
package_strip_v=0
# shellcheck disable=SC2034
package_files=("README.md=README.md" "LICENSE=LICENSE")

package_validate() {
	local tag=$1 version=$2 snapshot=$3 sdk=github.com/astr4liteEx/rpt/sdk
	[ "$snapshot" = 1 ] && return 0
	if [[ $tag != v* ]]; then
		echo "release.sh: rpt tags start with v: $tag" >&2
		return 1
	fi
	# go install …/cmd/rpt@$tag builds against the SDK go.mod requires, so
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
	# The Rust and Python SDKs carry rpt's version too, without the v.
	version=${tag#v}
	for file in sdk-rust/Cargo.toml sdk-python/pyproject.toml; do
		if ! grep -q "^version = \"$version\"\$" "$file"; then
			echo "release.sh: $file must say version = \"$version\"" >&2
			return 1
		fi
	done
	if ! grep -q "^__version__ = \"$version\"\$" sdk-python/src/rpt_sdk/__init__.py; then
		echo "release.sh: sdk-python/src/rpt_sdk/__init__.py must say __version__ = \"$version\"" >&2
		return 1
	fi
	return 0
}

package_stage() {
	local stage=$1
	# Directories are not data; keep their modes independent of the caller's umask.
	find "$stage" -type d -exec chmod 755 {} +
}
