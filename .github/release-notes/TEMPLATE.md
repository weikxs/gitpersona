<!--
  Release notes template. Keep them short: GitHub's release list shows only
  the top of the notes, so the download table comes right after one sentence,
  and nothing is said twice. The changelog keeps the details.

  One file per release: .github/release-notes/vX.Y.Z.md. The release workflow
  publishes it, word for word, as the GitHub release page, and stops when the
  file is missing or still contains TODO. Draft one from the changelog:

      scripts/release-notes.sh vX.Y.Z > .github/release-notes/vX.Y.Z.md

  Never commit messages, hashes, emails or names of other projects.
-->

# GitPersona vX.Y.Z — <!-- TODO: one-line theme -->

Released on `YYYY-MM-DD`. <!-- One sentence: what this release changes for you. -->

## Download

| Package | For | Install it by hand |
|---|---|---|
| [`gitpersona_X.Y.Z_darwin_arm64.tar.gz`](https://github.com/weikxs/gitpersona/releases/download/vX.Y.Z/gitpersona_X.Y.Z_darwin_arm64.tar.gz) | **macOS** 12+ on Apple silicon | `tar -xzf gitpersona_X.Y.Z_darwin_arm64.tar.gz gitpersona`, then move it to a folder on your PATH |
| [`gitpersona_X.Y.Z_linux_amd64.deb`](https://github.com/weikxs/gitpersona/releases/download/vX.Y.Z/gitpersona_X.Y.Z_linux_amd64.deb) | **Linux** x86_64: Debian, Ubuntu | `sudo apt install ./gitpersona_X.Y.Z_linux_amd64.deb` |
| [`gitpersona_X.Y.Z_linux_amd64.rpm`](https://github.com/weikxs/gitpersona/releases/download/vX.Y.Z/gitpersona_X.Y.Z_linux_amd64.rpm) | **Linux** x86_64: Fedora, RHEL, openSUSE | `sudo dnf install ./gitpersona_X.Y.Z_linux_amd64.rpm` |
| [`gitpersona_X.Y.Z_linux_amd64.pkg.tar.zst`](https://github.com/weikxs/gitpersona/releases/download/vX.Y.Z/gitpersona_X.Y.Z_linux_amd64.pkg.tar.zst) | **Linux** x86_64: Arch Linux | `sudo pacman -U ./gitpersona_X.Y.Z_linux_amd64.pkg.tar.zst` |
| [`checksums.txt`](https://github.com/weikxs/gitpersona/releases/download/vX.Y.Z/checksums.txt) | SHA-256 of each package | `sha256sum --ignore-missing -c checksums.txt` |

Or let the script pick: `curl -fsSL https://raw.githubusercontent.com/weikxs/gitpersona/main/install.sh | sh`.
Homebrew: `brew install weikxs/tap/gitpersona`. Other systems (Intel Mac, Linux arm64, Alpine):
`go install github.com/weikxs/gitpersona/cmd/gitpersona@vX.Y.Z`. Needs Git 2.31+, and gh 2.40+ for GitHub profiles.

## Before you upgrade

<!-- Only when something needs doing; one line each. -->

## What's new

<!-- 3–6 one-line bullets, security included. -->

## Notes

- The macOS binary is not signed by Apple; Homebrew and the script remove the quarantine flag, or allow it in System
  Settings → Privacy & Security ([details](https://github.com/weikxs/gitpersona/blob/vX.Y.Z/SECURITY.md#release-binaries-and-macos)).
- **Full changelog:** [vA.B.C...vX.Y.Z](https://github.com/weikxs/gitpersona/compare/vA.B.C...vX.Y.Z) · [CHANGELOG.md](https://github.com/weikxs/gitpersona/blob/vX.Y.Z/CHANGELOG.md)
- [README](https://github.com/weikxs/gitpersona#readme) · [简体中文](https://github.com/weikxs/gitpersona/blob/main/README.zh-CN.md) · [issues](https://github.com/weikxs/gitpersona/issues)
