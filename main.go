package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"time"
)

const usage = `Usage:
  shotmove [options] <path>
  shotmove [options] latest <path>

Options:
  -f, --force    Overwrite existing destination files
  -p, --parents  Create missing destination directories without asking
  -h, --help     Show this help

Select one or more recent screenshots from the macOS screenshot folder
(~/Desktop unless changed in the Screenshot app), or use "latest" to move
the newest screenshot immediately. An existing directory or a
path ending in / is a directory destination; otherwise it is a filename.
Flags may appear before or after the destination.`

type options struct {
	force, parents, latest, help bool
	path                         string
}

func parseArgs(args []string) (options, error) {
	var o options
	var positional []string
	parsing := true
	// latestLiteral records that "latest" came after "--" and names a file.
	latestLiteral := false
	for _, arg := range args {
		switch {
		case parsing && arg == "--":
			parsing = false
		case !parsing && arg == "latest" && len(positional) == 0:
			latestLiteral = true
			positional = append(positional, arg)
		case parsing && (arg == "-h" || arg == "--help"):
			o.help = true
		case parsing && (arg == "-f" || arg == "--force"):
			o.force = true
		case parsing && (arg == "-p" || arg == "--parents"):
			o.parents = true
		case parsing && (arg == "-fp" || arg == "-pf"):
			o.force, o.parents = true, true
		case parsing && strings.HasPrefix(arg, "-") && arg != "-":
			return o, fmt.Errorf("unknown option %q", arg)
		default:
			positional = append(positional, arg)
		}
	}
	if o.help {
		return o, nil
	}
	switch {
	case len(positional) == 1 && positional[0] == "latest" && !latestLiteral:
		return o, errors.New("latest requires a destination (use ./latest or -- latest for a file named latest)")
	case len(positional) == 1:
		o.path = positional[0]
	case len(positional) == 2 && positional[0] == "latest":
		o.latest, o.path = true, positional[1]
	default:
		return o, errors.New("expected <path> or latest <path>")
	}
	if o.path == "" {
		return o, errors.New("destination cannot be empty")
	}
	return o, nil
}

type screenshot struct {
	path  string
	taken time.Time
}

var screenshotPrefix = regexp.MustCompile(`(?i)^screen\s?shot(?:\s|[_-])`)

// macOS 13 and later put U+202F (narrow no-break space) before AM/PM, which
// \s does not match.
var screenshotTimestamp = regexp.MustCompile(`(?i)^screen\s?shot\s+(\d{4}-\d{2}-\d{2})\s+at\s+(\d{1,2}\.\d{2}\.\d{2})(?:[\s\x{202F}]*([ap]m))?`)

func takenAt(name string, fallback time.Time, loc *time.Location) time.Time {
	m := screenshotTimestamp.FindStringSubmatch(name)
	if m == nil {
		return fallback
	}
	s := m[1] + " " + m[2]
	layout := "2006-01-02 15.04.05"
	if m[3] != "" {
		s += " " + strings.ToUpper(m[3])
		layout = "2006-01-02 3.04.05 PM"
	}
	if t, err := time.ParseInLocation(layout, s, loc); err == nil {
		return t
	}
	return fallback
}

// screencaptureLocation returns the folder set in the Screenshot app's
// Options menu, or an error when none is set.
func screencaptureLocation() (string, error) {
	out, err := exec.Command("defaults", "read", "com.apple.screencapture", "location").Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// screenshotDir returns the folder macOS saves screenshots to. It falls back
// to ~/Desktop when no location is set or the configured folder does not
// exist, since a missing folder can hold no screenshots.
func screenshotDir(home string, location func() (string, error)) string {
	desktop := filepath.Join(home, "Desktop")
	loc, err := location()
	if err != nil || loc == "" {
		return desktop
	}
	loc = filepath.Clean(expandHome(loc, home))
	if info, err := os.Stat(loc); err != nil || !info.IsDir() {
		return desktop
	}
	return loc
}

// tildePath abbreviates paths under home with ~ for messages.
func tildePath(p, home string) string {
	if rel, err := filepath.Rel(home, p); err == nil && rel != ".." && !strings.HasPrefix(rel, "../") {
		if rel == "." {
			return "~"
		}
		return "~/" + rel
	}
	return p
}

func screenshots(dir string) ([]screenshot, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("reading screenshot folder: %w", err)
	}
	var shots []screenshot
	for _, e := range entries {
		name := e.Name()
		if !screenshotPrefix.MatchString(name) {
			continue
		}
		switch strings.ToLower(filepath.Ext(name)) {
		case ".png", ".jpg", ".jpeg", ".heic", ".heif", ".tiff", ".tif", ".bmp", ".gif", ".pdf", ".webp", ".jp2", ".pict", ".tga":
		default:
			continue
		}
		info, err := e.Info()
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			continue
		}
		shots = append(shots, screenshot{filepath.Join(dir, name), takenAt(name, info.ModTime(), time.Local)})
	}
	sort.Slice(shots, func(i, j int) bool {
		if shots[i].taken.Equal(shots[j].taken) {
			return shots[i].path > shots[j].path
		}
		return shots[i].taken.After(shots[j].taken)
	})
	return shots, nil
}

func recent(shots []screenshot) []screenshot {
	if len(shots) == 0 {
		return shots
	}
	cutoff := shots[0].taken.Add(-30 * time.Minute)
	i := 0
	for i < len(shots) && !shots[i].taken.Before(cutoff) {
		i++
	}
	return shots[:i]
}

func dateLabel(t, now time.Time) string {
	t, now = t.In(time.Local), now.In(time.Local)
	date := t.Format("Mon 2 Jan 2006")
	switch t.Format("2006-01-02") {
	case now.Format("2006-01-02"):
		date = "Today"
	case now.AddDate(0, 0, -1).Format("2006-01-02"):
		date = "Yesterday"
	}
	return date + " at " + t.Format("15:04:05")
}

type destination struct {
	path, display string
	directory     bool
}

func expandHome(p, home string) string {
	if p == "~" {
		return home
	}
	if strings.HasPrefix(p, "~/") {
		return filepath.Join(home, p[2:])
	}
	return p
}

func identifyDestination(raw, home string) (destination, error) {
	d := destination{path: expandHome(raw, home), display: raw, directory: strings.HasSuffix(raw, "/")}
	info, err := os.Stat(d.path)
	switch {
	case err == nil:
		if d.directory && !info.IsDir() {
			return d, fmt.Errorf("%s is not a directory", raw)
		}
		d.directory = info.IsDir()
	case errors.Is(err, os.ErrNotExist):
	default:
		return d, fmt.Errorf("checking destination: %w", err)
	}
	d.path = filepath.Clean(d.path)
	return d, nil
}

func (d destination) requiredDir() string {
	if d.directory {
		return d.path
	}
	return filepath.Dir(d.path)
}

func ensureDir(path string, parents bool, in io.Reader, out io.Writer, interactive bool) (bool, error) {
	info, err := os.Stat(path)
	if err == nil {
		if !info.IsDir() {
			return false, fmt.Errorf("%s is not a directory", path)
		}
		return true, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	if !parents {
		if !interactive {
			return false, fmt.Errorf("directory %s does not exist (use -p to create it)", path)
		}
		fmt.Fprintf(out, "Directory %s does not exist. Create it? [y/N] ", path)
		line, err := bufio.NewReader(in).ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return false, err
		}
		answer := strings.ToLower(strings.TrimSpace(line))
		if answer != "y" && answer != "yes" {
			return false, nil
		}
	}
	if err := os.MkdirAll(path, 0755); err != nil {
		return false, err
	}
	return true, nil
}

type movePlan struct {
	shot   screenshot
	target string
}

func planMoves(shots []screenshot, d destination, force bool) ([]movePlan, error) {
	if len(shots) > 1 && !d.directory {
		return nil, errors.New("multiple screenshots require a directory destination")
	}
	plans := make([]movePlan, 0, len(shots))
	for _, s := range shots {
		target := d.path
		if d.directory {
			target = filepath.Join(target, filepath.Base(s.path))
		}
		sourceInfo, err := os.Stat(s.path)
		if err != nil {
			return nil, err
		}
		info, err := os.Lstat(target)
		switch {
		case err == nil:
			if info.IsDir() {
				return nil, fmt.Errorf("destination %s is a directory", target)
			}
			if os.SameFile(sourceInfo, info) {
				return nil, fmt.Errorf("source and destination are the same file: %s", target)
			}
			if !force {
				return nil, fmt.Errorf("destination already exists: %s (use -f to overwrite)", target)
			}
		case errors.Is(err, os.ErrNotExist):
		default:
			return nil, err
		}
		plans = append(plans, movePlan{s, target})
	}
	return plans, nil
}

// publish renames src to dst. Without force it refuses to replace an
// existing dst, even one that appeared after preflight.
func publish(src, dst string, force bool) error {
	if force {
		return os.Rename(src, dst)
	}
	err := renameExclusive(src, dst)
	if err == nil || !exclusiveUnsupported(err) {
		return err
	}
	// Filesystems such as exFAT have no exclusive rename. Claim dst with an
	// empty placeholder created with O_EXCL, then rename over it.
	f, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	f.Close()
	if err := os.Rename(src, dst); err != nil {
		os.Remove(dst)
		return err
	}
	return nil
}

// moveFile moves src to dst. Cross-volume moves publish a complete temporary
// copy first.
func moveFile(src, dst string, force bool) error {
	err := publish(src, dst, force)
	if err == nil {
		return nil
	}
	if errors.Is(err, os.ErrExist) {
		return fmt.Errorf("destination already exists: %s (use -f to overwrite)", dst)
	}
	if !errors.Is(err, syscall.EXDEV) {
		return err
	}

	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".shotmove-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	if _, err := io.Copy(tmp, in); err != nil {
		return err
	}
	if err := tmp.Chmod(info.Mode().Perm()); err != nil {
		return err
	}
	if err := os.Chtimes(tmp.Name(), info.ModTime(), info.ModTime()); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := publish(tmp.Name(), dst, force); err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("destination already exists: %s (use -f to overwrite)", dst)
		}
		return err
	}
	if err := os.Remove(src); err != nil {
		return fmt.Errorf("destination created but could not remove source: %w", err)
	}
	return nil
}

func run(args []string) error {
	o, err := parseArgs(args)
	if err != nil {
		return fmt.Errorf("%w\n%s", err, usage)
	}
	if o.help {
		fmt.Println(usage)
		return nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	d, err := identifyDestination(o.path, home)
	if err != nil {
		return err
	}
	dir := screenshotDir(home, screencaptureLocation)
	shots, err := screenshots(dir)
	if err != nil {
		return err
	}
	if len(shots) == 0 {
		return fmt.Errorf("no screenshots found in %s", tildePath(dir, home))
	}
	var selected []screenshot
	if o.latest {
		selected = shots[:1]
	} else {
		selected, err = selectScreenshots(recent(shots), d)
		if err != nil {
			return err
		}
		if len(selected) == 0 {
			return nil
		}
	}
	ok, err := ensureDir(d.requiredDir(), o.parents, os.Stdin, os.Stdout, isTerminal(os.Stdin))
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	plans, err := planMoves(selected, d, o.force)
	if err != nil {
		return err
	}
	now := time.Now()
	for _, p := range plans {
		if err := moveFile(p.shot.path, p.target, o.force); err != nil {
			return fmt.Errorf("moving %s: %w", filepath.Base(p.shot.path), err)
		}
		target := fileLink(p.target, isTerminal(os.Stdout))
		if d.directory {
			fmt.Printf("Moved %s to %s\n", filepath.Base(p.shot.path), target)
		} else if o.latest {
			fmt.Printf("Moved latest screenshot (taken %s) to %s\n", strings.ToLower(dateLabel(p.shot.taken, now)), target)
		} else {
			fmt.Printf("Moved screenshot (taken %s) to %s\n", strings.ToLower(dateLabel(p.shot.taken, now)), target)
		}
	}
	return nil
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "shotmove:", err)
		os.Exit(1)
	}
}
