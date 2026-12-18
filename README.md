# shotmove

Move macOS screenshots out of the screenshot folder without hunting for their
filenames. shotmove runs on macOS only.

## Install

With [Homebrew](https://brew.sh):

```sh
brew install zafnz/tap/shotmove
```

Without Homebrew, this puts the latest release in `~/.local/bin`:

```sh
curl -fsSL https://raw.githubusercontent.com/zafnz/shotmove/main/install.sh | sh
```

Set `PREFIX=/usr/local` to install into `/usr/local/bin` instead, or
`VERSION=v0.1.0` to install a specific release. The script checks the download
against the release's `checksums.txt`.

With Go installed:

```sh
go install github.com/zafnz/shotmove@latest
```

Or download a binary from
[Releases](https://github.com/zafnz/shotmove/releases) and put it on your
`$PATH`. The release binaries are signed and notarized.

## Usage

```sh
shotmove latest .                  # Move the latest screenshot into this directory
shotmove latest blah.png           # Move it and rename it
shotmove ~/Pictures/               # Pick one or more screenshots
shotmove ~/Pictures/example.png    # Pick exactly one screenshot
shotmove -p latest ~/new/path/     # Create the missing directory automatically
shotmove -f latest blah.png        # Overwrite the existing file
```

The picker lists the newest screenshot and every screenshot taken within the
30 minutes preceding it, regardless of when the command is run. Use arrow
keys to navigate, Space to toggle selection (directories only), Enter to
move the selected files (or the highlighted one), and Esc or `q` to cancel.
The picker renders inline without capturing the mouse. Cmd-click any
screenshot’s timestamp in iTerm2 to open it before moving; after a move, the
success message links to the full destination path.

## Screenshot folder

shotmove reads screenshots from the folder chosen under Options > Save to in
the Screenshot app (Cmd-Shift-5), which macOS stores as
`com.apple.screencapture location`. If that setting is absent or names a
folder that does not exist, shotmove uses `~/Desktop`.

Screenshot timestamps are parsed from standard macOS English Screenshot
and Screen Shot filenames, including 12-hour and 24-hour time formats.
Recognised screenshot files with an unparseable date use their modification
time instead.

## Destinations

Existing directories and paths ending in `/` are directory destinations.
Other paths are filenames. Missing destination directories prompt for
confirmation, or are created without prompting with `-p` (or `--parents`).
Without a terminal, use `-p` if directories need to be created. Existing files
are never overwritten unless `-f` or `--force` is supplied. Flags can appear
before or after the destination; `--` ends flag parsing, so
`shotmove -- latest` picks a screenshot to save as a file named `latest`.

## Development

```sh
go test ./...
```

`TestMoveToExFAT` mounts a temporary exFAT disk image with `hdiutil`;
`go test -short ./...` skips it.

Pushing a `v*` tag that points at a commit on `main` runs the release
workflow. GoReleaser builds the macOS binaries, signs and notarizes them,
publishes a GitHub release, and updates the cask in `zafnz/homebrew-tap`.
The workflow needs these repository secrets: `HOMEBREW_TAP_GITHUB_TOKEN`,
`MACOS_SIGN_P12`, `MACOS_SIGN_PASSWORD`, `MACOS_NOTARY_KEY`,
`MACOS_NOTARY_KEY_ID` and `MACOS_NOTARY_ISSUER_ID`.
