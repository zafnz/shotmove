#!/bin/sh
# Installs the latest shotmove release into ~/.local/bin. macOS only.
#
#   curl -fsSL https://raw.githubusercontent.com/zafnz/shotmove/main/install.sh | sh
#
# PREFIX=/usr/local  install elsewhere (binary goes in $PREFIX/bin)
# VERSION=v0.1.0     install a specific release instead of the latest
set -eu

repo=zafnz/shotmove
prefix="${PREFIX:-$HOME/.local}"
bindir="$prefix/bin"
version="${VERSION:-}"

die() {
	echo "install.sh: $*" >&2
	exit 1
}

[ "$(uname -s)" = Darwin ] || die "shotmove runs on macOS only"
command -v curl >/dev/null 2>&1 || die "curl is required"

arch=$(uname -m)
case "$arch" in
x86_64) arch=amd64 ;;
arm64) arch=arm64 ;;
*) die "unsupported architecture: $arch" ;;
esac

# The latest release redirects to /releases/tag/<tag>, which avoids the
# GitHub API and its unauthenticated rate limit.
if [ -z "$version" ]; then
	latest=$(curl -fsSLI -o /dev/null -w '%{url_effective}' "https://github.com/$repo/releases/latest") ||
		die "could not reach github.com"
	version=${latest##*/tag/}
	[ "$version" != "$latest" ] || die "could not determine the latest version"
fi

number=${version#v}
base="https://github.com/$repo/releases/download/$version"
archive="shotmove_${number}_darwin_${arch}.tar.gz"

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM

curl -fsSL -o "$tmp/shotmove.tar.gz" "$base/$archive" || die "could not download $base/$archive"
curl -fsSL -o "$tmp/checksums.txt" "$base/checksums.txt" || die "could not download $base/checksums.txt"

expected=
while read -r sum name; do
	if [ "$name" = "$archive" ]; then
		expected=$sum
	fi
done <"$tmp/checksums.txt"
[ -n "$expected" ] || die "$archive is not listed in checksums.txt"

actual=$(shasum -a 256 "$tmp/shotmove.tar.gz")
actual=${actual%% *}
[ "$actual" = "$expected" ] || die "checksum mismatch for $archive: expected $expected, got $actual"

tar xzf "$tmp/shotmove.tar.gz" -C "$tmp" shotmove || die "unexpected archive contents"

mkdir -p "$bindir"
install -m 0755 "$tmp/shotmove" "$bindir/shotmove"

echo "shotmove $number installed to $bindir/shotmove"

case ":$PATH:" in
*":$bindir:"*) ;;
*) echo "install.sh: $bindir is not on your PATH" >&2 ;;
esac
