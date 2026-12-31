package profile

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

const sample = "\ufeff[GLOBAL]\r\niConnectionType = 1\r\nDescription = 旧值\r\nGATEWAYaddress  =\told.example.org  \r\nGatewayPort=443\r\nTunnelMode = 2\r\n; custom value\r\nPrivate = abc==\r\n[Other]\r\nGatewayPort=7777"

func contents(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
func TestEditRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := write(t, dir, "测试.ini", sample)
	if err := os.Chmod(path, 0640); err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(dir, "backup")
	editor, err := Edit(path)
	if err != nil || editor.Changed() || editor.Mode != 2 || editor.Port != "443" || editor.Description != "旧值" {
		t.Fatal(editor, err)
	}
	editor.Description = "研发=测试"
	editor.Mode = 0
	editor.Host = "vpn.example.org"
	editor.Port = "10443"
	editor.GM = true
	editor.Cover = true
	if !editor.Changed() {
		t.Fatal("not dirty")
	}
	if err = editor.Save(backup); err != nil {
		t.Fatal(err)
	}
	want := strings.NewReplacer("旧值", "研发=测试", "old.example.org", "vpn.example.org", "GatewayPort=443", "GatewayPort=10443", "TunnelMode = 2", "TunnelMode = 0", "[Other]", "iroutecoverEnable = 1\r\nigmalgorithmEnable = 1\r\n[Other]").Replace(sample)
	if got := contents(t, path); got != want {
		t.Fatalf("%q != %q", got, want)
	}
	matches, _ := filepath.Glob(filepath.Join(backup, "*.bak"))
	if len(matches) != 1 || contents(t, matches[0]) != sample {
		t.Fatal("missing exact backup")
	}
	for p, m := range map[string]os.FileMode{path: 0640, matches[0]: 0600} {
		info, err := os.Stat(p)
		if err != nil || info.Mode().Perm() != m {
			t.Fatal("permissions changed", p, err)
		}
	}
	if p := Read(path); !strings.Contains(p.Problem, "国密") || p.Gateway != "vpn.example.org:10443" || !p.Cover {
		t.Fatal(p)
	}
	again, err := Edit(path)
	if err != nil || again.Fields != editor.Fields {
		t.Fatal("reread mismatch", err)
	}
	again.GM = false
	if err = again.Save(backup); err != nil {
		t.Fatal(err)
	}
	if p := Read(path); p.Problem != "" || p.Mode != "0" || p.Description != "研发=测试" {
		t.Fatal(p)
	}
	if contents(t, matches[0]) != want {
		t.Fatal("backup not updated")
	}
}

func TestEditValidation(t *testing.T) {
	for _, tc := range []func(*Editor){
		func(e *Editor) { e.Port = "0" }, func(e *Editor) { e.Host = "https://example.org" },
		func(e *Editor) { e.Port = "65536" }, func(e *Editor) { e.Port = "12a" },
		func(e *Editor) { e.Description = "bad\r\nGatewayPort=9999" },
		func(e *Editor) { e.Mode = 4 },
	} {
		dir := t.TempDir()
		path := write(t, dir, "vpn.ini", sample)
		ed, err := Edit(path)
		if err != nil {
			t.Fatal(err)
		}
		tc(ed)
		if ed.Save(dir) == nil || contents(t, path) != sample {
			t.Fatal("original changed on invalid input")
		}
	}
}

func TestConflicts(t *testing.T) {
	dir := t.TempDir()
	path := write(t, dir, "vpn.ini", sample)
	ed, err := Edit(path)
	if err != nil {
		t.Fatal(err)
	}
	ed.Port = "8443"
	changed := sample + "\r\nnew=1"
	write(t, dir, "vpn.ini", changed)
	if !errors.Is(ed.Save(dir), ErrConflict) || contents(t, path) != changed {
		t.Fatal("overwrote external edit")
	}
	ed, err = Edit(path)
	if err != nil {
		t.Fatal(err)
	}
	ed.Port = "8443"
	lock, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = unix.Flock(int(lock.Fd()), unix.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	if ed.Save(dir) == nil {
		t.Fatal("ignored advisory lock")
	}
	lock.Close()
	if ed.Save(path) == nil || contents(t, path) != changed {
		t.Fatal("write without backup")
	}
	if err = os.Chmod(path, 0400); err != nil {
		t.Fatal(err)
	}
	if ed.Save(dir) == nil || contents(t, path) != changed {
		t.Fatal("changed read-only file")
	}
}

func TestEditorRestrictions(t *testing.T) {
	dir := t.TempDir()
	path := write(t, dir, "vpn.ini", "[GLOBAL]\niConnectionType=1\nGatewayAddress=test.example.org")
	ed, err := Edit(path)
	if err != nil {
		t.Fatal(err)
	}
	ed.Port = "8443"
	if err = ed.Save(dir); err != nil || Read(path).Gateway != "test.example.org:8443" {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.ini")
	if err = os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{link, write(t, dir, "sysconfig.ini", sample), write(t, dir, "KEY.ini", sample), write(t, dir, "other.ini", "[GLOBAL]\niConnectionType=2"), write(t, dir, "duplicate.ini", sample+"\n[GLOBAL]\nGatewayPort=7777")} {
		if _, err := Edit(bad); err == nil {
			t.Fatal("bad file accepted", bad)
		}
	}
}

func TestInstalledCopy(t *testing.T) {
	sourceDir := os.Getenv("ZVPN_TEST_INSTALLED")
	if sourceDir == "" {
		t.Skip("requires local profile copies")
	}
	files, err := filepath.Glob(filepath.Join(sourceDir, "*.ini"))
	if err != nil || len(files) == 0 {
		t.Fatal("no profiles")
	}
	dir := t.TempDir()
	for _, p := range files {
		raw := contents(t, p)
		path := write(t, dir, filepath.Base(p), raw)
		ed, err := Edit(path)
		if err != nil {
			t.Fatal(err)
		}
		old := ed.Fields
		ed.Cover = !old.Cover
		ed.Description = "测试"
		if err = ed.Save(dir); err != nil {
			t.Fatal(err)
		}
		ed, err = Edit(path)
		if err != nil || ed.Cover == old.Cover || ed.Description != "测试" {
			t.Fatal("failed to reload")
		}
		ed.Fields = old
		if err = ed.Save(dir); err != nil || contents(t, path) != raw {
			t.Fatal("not reversible", err)
		}
	}
	t.Logf("%d isolated copies restored byte for byte", len(files))
}
