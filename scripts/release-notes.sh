#!/bin/sh
# Drafts the release notes of one version from its section of CHANGELOG.md,
# in the layout of .github/release-notes/TEMPLATE.md:
#
#   scripts/release-notes.sh v0.2.0 > .github/release-notes/v0.2.0.md
#
# Short on purpose: GitHub's release list shows only the top of the notes,
# so the download table comes right after one sentence. The draft fills in
# the date, the summary, the downloads, the upgrading steps and the links,
# and leaves TODO comments for the theme and a few one-line bullets of
# what is new; the changelog keeps the details.
# The release workflow publishes the edited file, not this draft. Fails when
# the changelog has no section for the version.
#
# usage: scripts/release-notes.sh <tag> [CHANGELOG.md]
set -eu

tag=${1:?usage: release-notes.sh <tag> [changelog]}
changelog=${2:-CHANGELOG.md}
version=${tag#v}
repo=https://github.com/weikxs/gitpersona
dl="$repo/releases/download/$tag"

# trim drops leading and trailing blank lines.
trim() { sed -e '/./,$!d' | sed -e ':a' -e '/^\n*$/{$d;N;ba' -e '}'; }

# section prints the lines under "### $1" in this version's section.
section() {
	awk -v version="$version" -v want="$1" '
		/^## \[/ { inside = index($0, "## [" version "]") == 1; next }
		!inside { next }
		/^### / { current = substr($0, 5); next }
		current == want { print }
	' "$changelog" | trim
}

# block prints a heading and the CHANGELOG category, unless it is empty.
block() {
	body=$(section "$2")
	if [ -n "$body" ]; then printf '%s\n%s\n\n' "$1" "$body"; fi
}

heading=$(command grep -m1 "^## \[$version\]" "$changelog" || true)
if [ -z "$heading" ]; then
	echo "release-notes: CHANGELOG has no section for $version" >&2
	exit 1
fi
date=${heading##* - }
summary=$(awk -v version="$version" '
	/^## \[/ { inside = index($0, "## [" version "]") == 1; next }
	inside && /^### / { exit }
	inside { print }
' "$changelog" | trim)
# The version released before this one: the next section below it.
previous=$(awk -v version="$version" '
	/^## \[/ { if (found) { sub(/^## \[/, ""); sub(/\].*/, ""); print; exit } if (index($0, "## [" version "]") == 1) found = 1 }
' "$changelog")
upgrading=$(section Upgrading)
removed=$(section Removed)
deprecated=$(section Deprecated)

cat <<EOF
# GitPersona $tag — <!-- TODO: one-line theme -->

Released on \`$date\`. ${summary:-<!-- TODO: one sentence: what this release changes for you. -->}

## Download

| Package | For | Install it by hand |
|---|---|---|
| [\`gitpersona_${version}_darwin_arm64.tar.gz\`]($dl/gitpersona_${version}_darwin_arm64.tar.gz) | **macOS** 12+ on Apple silicon | \`tar -xzf gitpersona_${version}_darwin_arm64.tar.gz gitpersona\`, then move it to a folder on your PATH |
| [\`gitpersona_${version}_linux_amd64.deb\`]($dl/gitpersona_${version}_linux_amd64.deb) | **Linux** x86_64: Debian, Ubuntu | \`sudo apt install ./gitpersona_${version}_linux_amd64.deb\` |
| [\`gitpersona_${version}_linux_amd64.rpm\`]($dl/gitpersona_${version}_linux_amd64.rpm) | **Linux** x86_64: Fedora, RHEL, openSUSE | \`sudo dnf install ./gitpersona_${version}_linux_amd64.rpm\` |
| [\`gitpersona_${version}_linux_amd64.pkg.tar.zst\`]($dl/gitpersona_${version}_linux_amd64.pkg.tar.zst) | **Linux** x86_64: Arch Linux | \`sudo pacman -U ./gitpersona_${version}_linux_amd64.pkg.tar.zst\` |
| [\`checksums.txt\`]($dl/checksums.txt) | SHA-256 of each package | \`sha256sum --ignore-missing -c checksums.txt\` |

Or let the script pick: \`curl -fsSL https://raw.githubusercontent.com/weikxs/gitpersona/main/install.sh | sh\`.
Homebrew: \`brew install weikxs/tap/gitpersona\`. Other systems (Intel Mac, Linux arm64, Alpine):
\`go install github.com/weikxs/gitpersona/cmd/gitpersona@$tag\`. Needs Git 2.31+, and gh 2.40+ for GitHub profiles.

EOF
if [ -n "$upgrading$removed$deprecated" ]; then
	printf '## Before you upgrade\n\n'
	if [ -n "$upgrading" ]; then printf '%s\n\n' "$upgrading"; fi
	block "### Removed" Removed
	block "### Deprecated" Deprecated
fi
cat <<EOF
## What's new

<!-- TODO: 3–6 one-line bullets, security included; the changelog has the details. -->

## Notes

- The macOS binary is not signed by Apple; Homebrew and the script remove the quarantine flag, or allow it in System
  Settings → Privacy & Security ([details]($repo/blob/$tag/SECURITY.md#release-binaries-and-macos)).
EOF
if [ -n "$previous" ]; then
	printf -- '- **Full changelog:** [v%s...%s](%s/compare/v%s...%s) · [CHANGELOG.md](%s/blob/%s/CHANGELOG.md)\n' \
		"$previous" "$tag" "$repo" "$previous" "$tag" "$repo" "$tag"
else
	printf -- '- **Full changelog:** [CHANGELOG.md](%s/blob/%s/CHANGELOG.md)\n' "$repo" "$tag"
fi
cat <<EOF
- [README]($repo#readme) · [简体中文]($repo/blob/main/README.zh-CN.md) · [issues]($repo/issues)
EOF
