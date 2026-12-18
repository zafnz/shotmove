package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestArgs(t *testing.T) {
	o, err := parseArgs([]string{"-p", "latest", "blah.png", "--force"})
	if err != nil || !o.force || !o.parents || !o.latest || o.path != "blah.png" {
		t.Fatalf("unexpected options: %+v %v", o, err)
	}
	o, err = parseArgs([]string{"--", "-weird.png"})
	if err != nil || o.path != "-weird.png" {
		t.Fatalf("%+v %v", o, err)
	}
	if _, err := parseArgs([]string{"latest", "x", "y"}); err == nil {
		t.Fatal("accepted extra positional argument")
	}
	if _, err := parseArgs([]string{"-f", "latest"}); err == nil {
		t.Fatal("accepted latest without a destination")
	}
	o, err = parseArgs([]string{"--", "latest"})
	if err != nil || o.latest || o.path != "latest" {
		t.Fatalf("-- latest: %+v %v", o, err)
	}
}

func TestScreenshotsAndWindow(t *testing.T) {
	dir := t.TempDir()
	names := []string{
		"Screenshot 2026-12-18 at 13.01.13.png",
		"Screen Shot 2026-12-18 at 12.58.00 PM.png",
		"Screenshot 2026-12-18 at 12.31.13.png",
		"Screenshot 2026-12-18 at 12.31.12.png",
		"unrelated.png",
		"Screenshot 2026-12-18 at 15.00.00.txt",
	}
	for _, name := range names {
		write(t, filepath.Join(dir, name), name)
	}
	if err := os.Mkdir(filepath.Join(dir, "Screenshot 2026-12-18 at 15.00.00.png"), 0755); err != nil {
		t.Fatal(err)
	}
	shots, err := screenshots(dir)
	if err != nil || len(shots) != 4 {
		t.Fatalf("shots: %+v, err: %v", shots, err)
	}
	if filepath.Base(shots[0].path) != names[0] || filepath.Base(shots[1].path) != names[1] {
		t.Fatal("not sorted by screenshot timestamp")
	}
	if got := recent(shots); len(got) != 3 {
		t.Fatalf("30 minute range: %+v", got)
	}
	for name, want := range map[string]int{
		"Screenshot 2026-12-18 at 3.14.15\u202fPM.png":  15,
		"Screenshot 2026-12-18 at 3.14.15\u202fAM.png":  3,
		"Screenshot 2026-12-18 at 12.00.00\u202fAM.png": 0,
		"Screenshot 2026-12-18 at 3.14.15 pm.png":       15,
		"Screenshot 2026-12-18 at 15.14.15.png":         15,
	} {
		if got := takenAt(name, time.Time{}, time.UTC).Hour(); got != want {
			t.Errorf("%q: hour %d, want %d", name, got, want)
		}
	}
	fallback := time.Now()
	if !takenAt("Screenshot unknown.png", fallback, time.Local).Equal(fallback) {
		t.Fatal("did not use fallback timestamp")
	}
}

func TestScreenshotDir(t *testing.T) {
	home := t.TempDir()
	desktop := filepath.Join(home, "Desktop")
	shots := filepath.Join(home, "Pictures", "Shots")
	if err := os.MkdirAll(shots, 0755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(home, "file"), "")
	for _, tc := range []struct {
		loc  string
		err  error
		want string
	}{
		{"", os.ErrNotExist, desktop},
		{"", nil, desktop},
		{"~/Pictures/Shots", nil, shots},
		{shots + "/", nil, shots},
		{"~/missing", nil, desktop},
		{"~/file", nil, desktop},
	} {
		got := screenshotDir(home, func() (string, error) { return tc.loc, tc.err })
		if got != tc.want {
			t.Errorf("location %q (err %v): got %s, want %s", tc.loc, tc.err, got, tc.want)
		}
	}
	if got := tildePath(shots, home); got != "~/Pictures/Shots" {
		t.Errorf("tildePath: %s", got)
	}
	if got := tildePath("/elsewhere", home); got != "/elsewhere" {
		t.Errorf("tildePath: %s", got)
	}
}

func TestDestinations(t *testing.T) {
	home := t.TempDir()
	d, err := identifyDestination("~/", home)
	if err != nil || !d.directory || d.path != home {
		t.Fatalf("%+v %v", d, err)
	}
	d, err = identifyDestination("~/missing/", home)
	if err != nil || !d.directory || d.requiredDir() != filepath.Join(home, "missing") {
		t.Fatalf("%+v %v", d, err)
	}
	d, err = identifyDestination("~/missing/file.png", home)
	if err != nil || d.directory || d.requiredDir() != filepath.Join(home, "missing") {
		t.Fatalf("%+v %v", d, err)
	}

	var out strings.Builder
	if ok, err := ensureDir(d.requiredDir(), false, strings.NewReader("n\n"), &out, true); ok || err != nil {
		t.Fatalf("unexpected: %v %v", ok, err)
	}
	if ok, err := ensureDir(d.requiredDir(), false, strings.NewReader("yes\n"), &out, true); !ok || err != nil {
		t.Fatalf("unexpected: %v %v", ok, err)
	}
	if _, err := os.Stat(d.requiredDir()); err != nil {
		t.Fatal(err)
	}
	if ok, err := ensureDir(filepath.Join(home, "a", "b"), true, strings.NewReader(""), &out, false); !ok || err != nil {
		t.Fatalf("unexpected: %v %v", ok, err)
	}
}

func TestMoveCollisionAndForce(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "source.png"), filepath.Join(dir, "target.png")
	write(t, src, "new")
	write(t, dst, "old")
	d := destination{path: dst}
	shots := []screenshot{{src, time.Now()}}
	if _, err := planMoves(shots, d, false); err == nil {
		t.Fatal("expected preflight collision")
	}
	if _, err := planMoves(shots, destination{path: src}, true); err == nil {
		t.Fatal("allowed moving onto self")
	}
	if err := moveFile(src, dst, false); err == nil {
		t.Fatal("overwrote without force")
	}
	for path, want := range map[string]string{src: "new", dst: "old"} {
		b, err := os.ReadFile(path)
		if err != nil || string(b) != want {
			t.Fatalf("%s %s %v", path, b, err)
		}
	}
	if _, err := planMoves(shots, d, true); err != nil {
		t.Fatal(err)
	}
	if err := moveFile(src, dst, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Fatalf("source still exists: %v", err)
	}
	if b, err := os.ReadFile(dst); err != nil || string(b) != "new" {
		t.Fatalf("destination %s %v", b, err)
	}
}

func TestMultiMovePreflight(t *testing.T) {
	root := t.TempDir()
	dest := filepath.Join(root, "dest")
	if err := os.Mkdir(dest, 0755); err != nil {
		t.Fatal(err)
	}
	a, b := filepath.Join(root, "a.png"), filepath.Join(root, "b.png")
	write(t, a, "a")
	write(t, b, "b")
	write(t, filepath.Join(dest, "b.png"), "old")
	shots := []screenshot{{a, time.Now()}, {b, time.Now()}}
	if _, err := planMoves(shots, destination{path: dest, directory: true}, false); err == nil {
		t.Fatal("expected collision on second file")
	}
	if _, err := os.Stat(filepath.Join(dest, "a.png")); !os.IsNotExist(err) {
		t.Fatal("preflight moved a file")
	}
	if _, err := planMoves(shots, destination{path: filepath.Join(root, "file.png")}, false); err == nil {
		t.Fatal("expected multi-file path error")
	}
}

func TestPicker(t *testing.T) {
	shots := []screenshot{{path: "a"}, {path: "b"}, {path: "c"}}
	key := func(m picker, k tea.KeyMsg) picker {
		next, _ := m.Update(k)
		return next.(picker)
	}
	m := picker{shots: shots, dest: destination{directory: true}, checked: map[int]bool{}, height: 8}
	m = key(m, tea.KeyMsg{Type: tea.KeySpace})
	m = key(m, tea.KeyMsg{Type: tea.KeyDown})
	m = key(m, tea.KeyMsg{Type: tea.KeyDown})
	if m.offset != 2 {
		t.Fatalf("did not scroll: %+v", m)
	}
	m = key(m, tea.KeyMsg{Type: tea.KeySpace})
	m = key(m, tea.KeyMsg{Type: tea.KeyEnter})
	if len(m.result) != 2 || m.result[0].path != "a" || m.result[1].path != "c" {
		t.Fatalf("unexpected result: %+v", m.result)
	}
	m = picker{shots: shots, dest: destination{}, checked: map[int]bool{}, height: 24}
	m = key(m, tea.KeyMsg{Type: tea.KeySpace})
	if len(m.checked) != 0 {
		t.Fatal("filename mode allowed selection")
	}
	m = key(m, tea.KeyMsg{Type: tea.KeyDown})
	m = key(m, tea.KeyMsg{Type: tea.KeyEnter})
	if len(m.result) != 1 || m.result[0].path != "b" {
		t.Fatalf("unexpected result: %+v", m.result)
	}
}

func TestDateLabel(t *testing.T) {
	now := time.Date(2026, 12, 18, 13, 0, 0, 0, time.Local)
	if dateLabel(now, now) != "Today at 13:00:00" || dateLabel(now.AddDate(0, 0, -1), now) != "Yesterday at 13:00:00" {
		t.Fatal("bad relative date")
	}
}

func TestFileLink(t *testing.T) {
	path := "/Users/test/Desktop/Screenshot 2026-12-18 at 13.01.13.png"
	link := fileLink(path, true)
	if !strings.Contains(link, "\x1b]8;;file:///Users/test/Desktop/Screenshot%202026-12-18%20at%2013.01.13.png\x1b\\") ||
		!strings.Contains(link, path+"\x1b]8;;\x1b\\") {
		t.Fatalf("invalid hyperlink: %q", link)
	}
	if fileLink(path, false) != path {
		t.Fatal("non-terminal output contained an escape sequence")
	}
	now := time.Date(2026, 12, 18, 13, 1, 13, 0, time.Local)
	other := "/another screenshot.png"
	earlier := now.Add(-time.Minute)
	m := picker{
		shots:   []screenshot{{path: path, taken: now}, {path: other, taken: earlier}},
		checked: map[int]bool{}, height: 24, now: now,
	}
	view := m.View()
	if !strings.Contains(view, hyperlink(path, "Today at 13:01:13")) ||
		!strings.Contains(view, hyperlink(other, "Today at 13:00:13")) {
		t.Fatalf("timestamp links missing: %q", view)
	}
	if strings.Contains(view, "Source:") || strings.Contains(view, path) || strings.Contains(view, other) {
		t.Fatal("picker displays source paths")
	}
}
