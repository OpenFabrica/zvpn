package profile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, dir, name, data string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestExistingDirectory(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "config")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	source := "\ufeff[GLOBAL]\r\niConnectionType = 1\r\nGatewayAddress = vpn.example.org\r\nGatewayPort = 10443\r\nTunnelMode = 2\r\niroutecoverEnable = 0\r\nDescription=a=b\r\n"
	path := write(t, dir, "测试.ini", source)
	write(t, dir, "test.INI", strings.ReplaceAll(source, "iroutecoverEnable = 0", "iroutecoverEnable=1"))
	write(t, base, "sysconfig.ini", "[ADVANCED]\nClientLastAccessSession = 测试.ini\n[Session2]\nProfileUser = alice\nProfileInfo = sensitive\nProfileName = 测试.ini\n[User3]\nProfileUser=other\n[Session5]\nProfileUser=bob\nProfileName=test.INI\n")
	if err := os.Symlink(path, filepath.Join(dir, "linked.ini")); err != nil {
		t.Fatal(err)
	}
	all, err := Load(dir)
	if err != nil || len(all) != 2 {
		t.Fatalf("%v %v", all, err)
	}
	if all[1] != (Profile{Path: path, Name: "测试", Description: "a=b", User: "alice", Gateway: "vpn.example.org:10443", Mode: "2", Last: true}) || !all[0].Cover || all[0].User != "bob" {
		t.Fatalf("%+v", all)
	}
	m, err := readINI(filepath.Join(base, "sysconfig.ini"), true)
	if err != nil || len(m["session2"]) != 2 || len(m["user3"]) > 0 {
		t.Fatal("unexpected metadata")
	}
	b, _ := os.ReadFile(path)
	if string(b) != source {
		t.Fatal("source changed")
	}
}

func TestRejectInvalid(t *testing.T) {
	dir := t.TempDir()
	for _, extra := range []string{"GatewayPort=65536", "GatewayPort=0", "GatewayPort=abc", "GatewayAddress=other", "igmalgorithmEnable=1", "TunnelMode=1", "sign_certificate=file", "PreflinkEnable=1"} {
		p := Read(write(t, dir, "test.ini", "[global]\nGatewayAddress=192.0.2.1\niConnectionType=1\n"+extra))
		if p.Problem == "" {
			t.Errorf("accepted %s", extra)
		}
	}
	for _, host := range []string{"", "bad/host", "[::1]", "https://example.com", "vpn;exit", "999.0.0.0", "-host", "a..b"} {
		if validHost(host) {
			t.Errorf("accepted %s", host)
		}
	}
}

func TestInstalledProfiles(t *testing.T) {
	dir := os.Getenv("ZVPN_TEST_INSTALLED")
	if dir == "" {
		t.Skip("set ZVPN_TEST_INSTALLED for read-only integration check")
	}
	all, err := Load(dir)
	if err != nil || len(all) == 0 {
		t.Fatal("failed to read installed profiles")
	}
	var last, users, cover int
	for _, p := range all {
		if p.Problem != "" || p.Gateway == "" {
			t.Fatal("profile did not load", p.Problem)
		}
		if p.Last {
			last++
		}
		if p.User != "" {
			users++
		}
		if p.Cover {
			cover++
		}
	}
	t.Logf("loaded=%d last=%d usernames=%d route cover=%d", len(all), last, users, cover)
}
