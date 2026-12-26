#!/bin/sh
# GitPersona installer for macOS and Linux.
#
#   curl -fsSL https://raw.githubusercontent.com/weikxs/gitpersona/main/install.sh | sh
#
# It picks the package for this system, downloads it from the GitHub release
# and checks it against the release's checksums.txt. On a Mac (Apple silicon)
# it installs the gitpersona binary and makes sure its directory is on PATH;
# on Linux (x86_64) it installs the .deb, the .rpm or the Arch package with
# the system's package manager (sudo may ask for your password), which puts
# gitpersona in /usr/bin. Nothing else is changed.
#
# Options (or the environment variables in brackets):
#   --version <tag>     install this release, such as v0.3.0 [GITPERSONA_VERSION]; default: the latest
#   --format <format>   Linux: deb, rpm or arch [GITPERSONA_FORMAT]; default: what this system uses
#   --dir <directory>   Mac: install here [GITPERSONA_INSTALL_DIR]; default: ~/.local/bin, or /usr/local/bin as root
#   --no-modify-path    Mac: do not add the directory to your shell's startup file [GITPERSONA_NO_MODIFY_PATH=1]
#   --help              show this help
#
# Run it again to upgrade. Uninstall: `gitpersona uninstall`, then remove the
# package (Linux) or delete the binary (Mac).
set -eu

REPO="weikxs/gitpersona"
BASE_URL="${GITPERSONA_BASE_URL:-https://github.com/$REPO/releases}"
PATH_MARK="# Added by the GitPersona installer"

say() { printf 'gitpersona-install: %s\n' "$*"; }
fail() {
	printf 'gitpersona-install: error: %s\n' "$*" >&2
	exit 1
}

usage() {
	cat <<'EOF'
GitPersona installer for macOS and Linux.

  curl -fsSL https://raw.githubusercontent.com/weikxs/gitpersona/main/install.sh | sh
  curl -fsSL https://raw.githubusercontent.com/weikxs/gitpersona/main/install.sh | sh -s -- [options]

Options (or environment variables):
  --version <tag>     install this release, such as v0.3.0 (GITPERSONA_VERSION); default: the latest
  --format <format>   Linux: deb, rpm or arch (GITPERSONA_FORMAT); default: what this system uses
  --dir <directory>   Mac: install here (GITPERSONA_INSTALL_DIR); default: ~/.local/bin, or /usr/local/bin as root
  --no-modify-path    Mac: do not add the directory to your shell's startup file (GITPERSONA_NO_MODIFY_PATH=1)
  --help              show this help

On Linux the package manager installs /usr/bin/gitpersona; sudo may ask for your password.

Run it again to upgrade.
EOF
}

parse_args() {
	version="${GITPERSONA_VERSION:-}"
	format="${GITPERSONA_FORMAT:-}"
	install_dir="${GITPERSONA_INSTALL_DIR:-}"
	modify_path=1
	[ "${GITPERSONA_NO_MODIFY_PATH:-}" = "1" ] && modify_path=0
	while [ $# -gt 0 ]; do
		case "$1" in
		--version) [ $# -ge 2 ] || fail "--version needs a tag, such as v0.1.0"; version="$2"; shift 2 ;;
		--version=*) version="${1#*=}"; shift ;;
		--format) [ $# -ge 2 ] || fail "--format needs deb, rpm or arch"; format="$2"; shift 2 ;;
		--format=*) format="${1#*=}"; shift ;;
		--dir) [ $# -ge 2 ] || fail "--dir needs a directory"; install_dir="$2"; shift 2 ;;
		--dir=*) install_dir="${1#*=}"; shift ;;
		--no-modify-path) modify_path=0; shift ;;
		-h | --help) usage; exit 0 ;;
		*) fail "unknown option: $1 (see --help)" ;;
		esac
	done
	case "$version" in
	"" | v*) ;;
	*) version="v$version" ;;
	esac
	[ -z "$version" ] || is_tag "$version" || fail "not a release tag: $version (expected something like v0.3.0)"
	case "$format" in
	"" | deb | rpm | arch) ;;
	*) fail "unknown --format: $format (deb, rpm or arch)" ;;
	esac
}

# check_base_url refuses a download location other than HTTPS, except plain
# HTTP on this machine (the release checks serve packages locally), and any
# with user information.
check_base_url() {
	case "$BASE_URL" in
	*@*) fail "GITPERSONA_BASE_URL must not contain user information" ;;
	https://*) ;;
	http://127.0.0.1:* | http://127.0.0.1/* | http://localhost:* | http://localhost/*) ;;
	*) fail "GITPERSONA_BASE_URL must use https:// (plain http only on 127.0.0.1 or localhost)" ;;
	esac
}

# secure is true unless the packages come from this machine over plain HTTP.
secure() {
	case "$BASE_URL" in https://*) return 0 ;; esac
	return 1
}

detect_platform() {
	case "$(uname -s)" in
	Darwin) os=darwin ;;
	Linux) os=linux ;;
	*) fail "$(uname -s) is not supported yet; GitPersona runs on macOS and Linux" ;;
	esac
	case "$(uname -m)" in
	x86_64 | amd64) arch=amd64 ;;
	arm64 | aarch64) arch=arm64 ;;
	*) fail "$(uname -m) CPUs are not supported; GitPersona runs on x86_64 and arm64" ;;
	esac
	# An x86_64 shell under Rosetta on an Apple silicon Mac: use the native build.
	if [ "$os" = darwin ] && [ "$arch" = amd64 ] &&
		[ "$(sysctl -n sysctl.proc_translated 2>/dev/null || echo 0)" = 1 ]; then
		arch=arm64
	fi
}

# is_tag TAG succeeds for a release tag such as v0.1.0 or v0.2.0-rc.1, and
# nothing else: the tag becomes part of URLs and file names.
is_tag() {
	case "$1" in *[!0-9A-Za-z.-]*) return 1 ;; esac # one line, no / or $
	printf '%s\n' "$1" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$'
}

detect_tools() {
	if command -v curl >/dev/null 2>&1; then
		downloader=curl
	elif command -v wget >/dev/null 2>&1; then
		downloader=wget
		# Never follow a redirect to plain http; BusyBox wget lacks the option.
		wget_https=""
		if wget --help 2>&1 | grep -q -- '--https-only'; then
			wget_https="--https-only"
		fi
	else
		fail "curl or wget is needed to download GitPersona"
	fi
	if command -v sha256sum >/dev/null 2>&1; then
		hasher="sha256sum"
	elif command -v shasum >/dev/null 2>&1; then
		hasher="shasum -a 256"
	else
		fail "sha256sum or shasum is needed to check the download"
	fi
	command -v tar >/dev/null 2>&1 || fail "tar is needed to unpack the download"
}

# download URL FILE
download() {
	if [ "$downloader" = curl ]; then
		if secure; then
			curl --proto '=https' --tlsv1.2 -fsSL --retry 3 -o "$2" "$1"
		else
			curl -fsSL --retry 3 -o "$2" "$1"
		fi
	elif secure; then
		# shellcheck disable=SC2086 # wget_https is empty or one option
		wget -q $wget_https -O "$2" "$1"
	else
		wget -q -O "$2" "$1"
	fi
}

# latest_version prints the tag of the newest release, read from where
# releases/latest redirects (no API call, so no rate limit).
latest_version() {
	if [ "$downloader" = curl ] && ! secure; then
		url=$(curl -fsSLI -o /dev/null -w '%{url_effective}' "$BASE_URL/latest")
	elif [ "$downloader" = curl ]; then
		url=$(curl --proto '=https' --tlsv1.2 -fsSLI -o /dev/null -w '%{url_effective}' "$BASE_URL/latest")
	elif ! secure; then
		url=$(wget -S --spider "$BASE_URL/latest" 2>&1 | sed -n 's/^ *[Ll]ocation: *//p' | tail -n 1 | tr -d '\r')
	else
		# shellcheck disable=SC2086 # wget_https is empty or one option
		url=$(wget -S --spider $wget_https "$BASE_URL/latest" 2>&1 | sed -n 's/^ *[Ll]ocation: *//p' | tail -n 1 | tr -d '\r')
	fi
	tag="${url##*/}"
	is_tag "$tag" || fail "could not find the latest release at $BASE_URL/latest"
	printf '%s\n' "$tag"
}

choose_dir() {
	if [ -z "$install_dir" ]; then
		if [ "$(id -u)" = 0 ]; then install_dir=/usr/local/bin; else install_dir="$HOME/.local/bin"; fi
	fi
	case "$install_dir" in
	"~"/*) install_dir="$HOME/${install_dir#"~/"}" ;;
	/*) ;;
	*) install_dir="$(pwd)/$install_dir" ;;
	esac
	mkdir -p "$install_dir" || fail "cannot create $install_dir"
	[ -w "$install_dir" ] || fail "$install_dir is not writable; choose another with --dir, or run as root"
}

# arch_like is true on Arch Linux and distributions based on it, by
# /etc/os-release (other distributions can have pacman without being Arch).
arch_like() {
	grep -Eqs '^(ID|ID_LIKE)="?([^"]* )?arch( [^"]*)?"?$' /etc/os-release
}

# choose_format picks deb, rpm or arch for this Linux, unless --format chose
# one. Without a package manager GitPersona has a package for, it says how to
# build from source instead.
choose_format() {
	if [ -n "$format" ]; then return 0; fi
	if command -v apt-get >/dev/null 2>&1 && command -v dpkg >/dev/null 2>&1; then
		format=deb
	elif arch_like && command -v pacman >/dev/null 2>&1; then
		format=arch
	elif command -v rpm >/dev/null 2>&1 &&
		{ command -v dnf >/dev/null 2>&1 || command -v zypper >/dev/null 2>&1 || command -v yum >/dev/null 2>&1; }; then
		format=rpm
	else
		format=none
	fi
}

# candidates prints the file names that can install this release here, in
# order: the archive, which releases up to 0.2.0 had for every system and CPU
# (so they install the way they were published), then the package for this
# system, which later releases have for Linux instead.
candidates() {
	v="${version#v}"
	printf 'gitpersona_%s_%s_%s.tar.gz\n' "$v" "$os" "$arch"
	[ "$os" = linux ] || return 0
	case "$format" in
	deb) printf 'gitpersona_%s_linux_%s.deb\n' "$v" "$arch" ;;
	rpm) printf 'gitpersona_%s_linux_%s.rpm\n' "$v" "$arch" ;;
	arch) printf 'gitpersona_%s_linux_%s.pkg.tar.zst\n' "$v" "$arch" ;;
	esac
}

# no_package explains why this release has nothing for this system.
no_package() {
	if [ "$os" = darwin ]; then
		fail "GitPersona $version has no build for Intel Macs (Apple silicon only after 0.2.0); build it with: go install github.com/weikxs/gitpersona/cmd/gitpersona@$version"
	fi
	if [ "$arch" != amd64 ]; then
		fail "GitPersona $version has no package for Linux on $arch (x86_64 only after 0.2.0); build it with: go install github.com/weikxs/gitpersona/cmd/gitpersona@$version"
	fi
	if [ "$format" = none ]; then
		fail "no apt, dnf, zypper, yum or pacman found, so no package of GitPersona $version fits this system; build it with: go install github.com/weikxs/gitpersona/cmd/gitpersona@$version"
	fi
	fail "GitPersona $version has no $format package; choose another --version or --format"
}

# fetch_and_verify downloads checksums.txt, then the first file for this
# system that it lists, into $tmp, and stops unless the file's SHA-256 matches.
fetch_and_verify() {
	download "$BASE_URL/download/$version/checksums.txt" "$tmp/checksums.txt" ||
		fail "could not download checksums.txt for $version; is $version a GitPersona release?"
	file=""
	expected=""
	for candidate in $(candidates); do
		expected=$(awk -v f="$candidate" '$2 == f || $2 == "*" f { print $1 }' "$tmp/checksums.txt")
		if [ -n "$expected" ]; then
			file=$candidate
			break
		fi
	done
	[ -n "$file" ] || no_package
	say "downloading $file ($version)"
	download "$BASE_URL/download/$version/$file" "$tmp/$file" || fail "could not download $file"
	actual=$(cd "$tmp" && $hasher "$file" | awk '{ print $1 }')
	[ "$expected" = "$actual" ] || fail "checksum mismatch for $file (expected $expected, got $actual); nothing was installed"
	say "checksum OK"
}

# as_root runs a command as root: directly when already root, otherwise with sudo.
as_root() {
	if [ "$(id -u)" = 0 ]; then
		"$@"
	elif command -v sudo >/dev/null 2>&1; then
		sudo "$@"
	else
		fail "installing a system package needs root; run as root or install sudo"
	fi
}

install_package() {
	[ -z "$install_dir" ] || say "note: --dir is for the Mac; the package installs /usr/bin/gitpersona"
	[ "$(id -u)" = 0 ] || say "installing $file with the package manager; sudo may ask for your password"
	case "$file" in
	*.deb)
		command -v apt-get >/dev/null 2>&1 || fail "apt-get is needed for the .deb"
		as_root apt-get install -y "$tmp/$file" || fail "apt could not install $file"
		;;
	*.rpm)
		if command -v dnf >/dev/null 2>&1; then
			as_root dnf install -y "$tmp/$file" || fail "dnf could not install $file"
		elif command -v zypper >/dev/null 2>&1; then
			as_root zypper --non-interactive install --allow-unsigned-rpm "$tmp/$file" || fail "zypper could not install $file"
		elif command -v yum >/dev/null 2>&1; then
			as_root yum install -y "$tmp/$file" || fail "yum could not install $file"
		else
			fail "dnf, zypper or yum is needed for the .rpm"
		fi
		;;
	*.pkg.tar.zst)
		command -v pacman >/dev/null 2>&1 || fail "pacman is needed for the Arch package"
		as_root pacman -U --noconfirm --needed "$tmp/$file" || fail "pacman could not install $file"
		;;
	esac
	installed=/usr/bin/gitpersona
	"$installed" version >/dev/null 2>&1 || fail "the package was installed but $installed does not run"
	say "installed $("$installed" version) as $installed"
	found=$(command -v gitpersona 2>/dev/null || true)
	if [ -n "$found" ] && [ "$found" != "$installed" ]; then
		say "note: $found comes first on your PATH, probably from an older installer; remove it and the PATH line"
		say "marked \"$PATH_MARK\" in your shell's startup file, then run \`gitpersona apply\` so Git uses $installed"
	fi
}

install_binary() {
	tar -xzf "$tmp/$file" -C "$tmp" gitpersona || fail "could not unpack $file"
	chmod 755 "$tmp/gitpersona"
	if [ "$os" = darwin ]; then
		xattr -d com.apple.quarantine "$tmp/gitpersona" 2>/dev/null || true
	fi
	# Copy next to the target, then rename, so a running gitpersona is never
	# left half-written.
	cp "$tmp/gitpersona" "$install_dir/.gitpersona.new" || fail "cannot write to $install_dir"
	mv -f "$install_dir/.gitpersona.new" "$install_dir/gitpersona"
	"$install_dir/gitpersona" version >/dev/null 2>&1 || fail "the installed binary does not run on this system"
	say "installed $("$install_dir/gitpersona" version) to $install_dir/gitpersona"
}

on_path() {
	case ":${PATH:-}:" in *":$1:"*) return 0 ;; esac
	return 1
}

# startup_file prints the file the login shell reads for PATH.
startup_file() {
	case "$(basename "${SHELL:-sh}")" in
	zsh) printf '%s\n' "${ZDOTDIR:-$HOME}/.zshrc" ;;
	bash)
		if [ "$os" = darwin ]; then printf '%s\n' "$HOME/.bash_profile"; else printf '%s\n' "$HOME/.bashrc"; fi
		;;
	fish) printf '%s\n' "${XDG_CONFIG_HOME:-$HOME/.config}/fish/conf.d/gitpersona-path.fish" ;;
	*) printf '%s\n' "$HOME/.profile" ;;
	esac
}

ensure_path() {
	if on_path "$install_dir"; then return 0; fi
	if [ "$modify_path" = 0 ]; then
		say "$install_dir is not on your PATH; add it to use \`gitpersona\` by name"
		return 0
	fi
	rc=$(startup_file)
	if [ -f "$rc" ] && grep -qF "$PATH_MARK" "$rc"; then
		say "$rc already adds the install directory to PATH; open a new terminal"
		return 0
	fi
	mkdir -p "$(dirname "$rc")"
	case "$rc" in
	*.fish) line="fish_add_path -g \"$install_dir\"" ;;
	*) line="export PATH=\"$install_dir:\$PATH\"" ;;
	esac
	printf '\n%s\n%s\n' "$PATH_MARK" "$line" >>"$rc"
	say "added $install_dir to PATH in $rc; open a new terminal (or run: $line)"
}

# warn_shadowed says when another gitpersona comes first on PATH.
warn_shadowed() {
	found=$(command -v gitpersona 2>/dev/null || true)
	if [ -n "$found" ] && [ "$found" != "$install_dir/gitpersona" ]; then
		say "note: $found comes first on your PATH; remove it or put $install_dir first"
	fi
}

main() {
	parse_args "$@"
	check_base_url
	detect_platform
	detect_tools
	[ "$os" = linux ] && choose_format
	[ -n "$version" ] || version=$(latest_version)
	tmp=$(mktemp -d 2>/dev/null || mktemp -d -t gitpersona)
	trap 'rm -rf "$tmp"' EXIT INT TERM
	fetch_and_verify
	case "$file" in
	*.tar.gz)
		choose_dir
		install_binary
		ensure_path
		warn_shadowed
		;;
	*) install_package ;;
	esac
	say "done. Next: sign in to each GitHub account with \`gh auth login\`, then run \`gitpersona setup --web\`"
}

main "$@"
