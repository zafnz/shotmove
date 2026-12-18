# shotmove

Move macOS screenshots from `~/Desktop` without hunting for their filenames.

## Install

```sh
go install .
```

Ensure `$(go env GOPATH)/bin` is in your PATH.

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
move the selected files (or the highlighted one), and Esc to cancel. The
picker renders inline without capturing the mouse. Cmd-click any screenshot’s
timestamp in iTerm2 to open it before moving; after a
move, the success message links to the full destination path.

Screenshot timestamps are parsed from standard macOS English Screenshot
and Screen Shot filenames, including 12-hour and 24-hour time formats.
Recognised screenshot files with an unparseable date use their modification
time instead.

Existing directories and paths ending in `/` are directory destinations.
Other paths are filenames. Missing destination directories prompt for
confirmation, or are created without prompting with `-p`. Without a terminal,
use `-p` if directories need to be created. Existing files are never
overwritten unless `-f` or `--force` is supplied. Flags can appear before
or after the destination; `--` ends flag parsing.

## Tests

```sh
go test ./...
```
