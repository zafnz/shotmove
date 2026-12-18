package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// exFATVolume mounts a scratch exFAT disk image. exFAT has no RENAME_EXCL.
func exFATVolume(t *testing.T) string {
	t.Helper()
	if testing.Short() {
		t.Skip("mounts a disk image")
	}
	dir := t.TempDir()
	img, mnt := filepath.Join(dir, "vol.dmg"), filepath.Join(dir, "mnt")
	if out, err := exec.Command("hdiutil", "create", "-quiet", "-size", "8m", "-fs", "ExFAT", "-volname", "SHOTMOVE", img).CombinedOutput(); err != nil {
		t.Skipf("hdiutil create: %v %s", err, out)
	}
	if out, err := exec.Command("hdiutil", "attach", "-quiet", "-nobrowse", "-mountpoint", mnt, img).CombinedOutput(); err != nil {
		t.Skipf("hdiutil attach: %v %s", err, out)
	}
	t.Cleanup(func() { exec.Command("hdiutil", "detach", "-quiet", "-force", mnt).Run() })
	return mnt
}

func TestMoveToExFAT(t *testing.T) {
	vol := exFATVolume(t)
	local := t.TempDir()
	check := func(path, want string) {
		t.Helper()
		if b, err := os.ReadFile(path); err != nil || string(b) != want {
			t.Fatalf("%s: %q %v, want %q", path, b, err, want)
		}
	}

	// Cross-volume move onto exFAT.
	src, dst := filepath.Join(local, "a.png"), filepath.Join(vol, "a.png")
	write(t, src, "first")
	if err := moveFile(src, dst, false); err != nil {
		t.Fatal(err)
	}
	check(dst, "first")
	write(t, src, "second")
	if err := moveFile(src, dst, false); err == nil {
		t.Fatal("overwrote without force")
	}
	check(dst, "first")
	check(src, "second")
	if err := moveFile(src, dst, true); err != nil {
		t.Fatal(err)
	}
	check(dst, "second")

	// Same-volume move within exFAT.
	other := filepath.Join(vol, "b.png")
	write(t, other, "third")
	if err := moveFile(other, dst, false); err == nil {
		t.Fatal("overwrote without force")
	}
	check(dst, "second")
	moved := filepath.Join(vol, "c.png")
	if err := moveFile(other, moved, false); err != nil {
		t.Fatal(err)
	}
	check(moved, "third")

	entries, _ := os.ReadDir(vol)
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".shotmove-") || !strings.HasPrefix(name, ".") && name != "a.png" && name != "c.png" {
			t.Errorf("unexpected file left on volume: %s", name)
		}
	}
}
