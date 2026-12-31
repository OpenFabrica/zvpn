package main

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"zvpn/internal/profile"
	"zvpn/internal/tunnel"
)

func TestKeychainRoundTrip(t *testing.T) {
	if os.Getenv("ZVPN_TEST_KEYCHAIN") != "1" {
		t.Skip("opt in to temporary macOS Keychain item")
	}
	store := mygo.Secrets.Service("app.zvpn.test")
	key := rand.Text()
	value := []byte(rand.Text())
	defer clear(value)
	if err := store.Set(key, value); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Delete(key); err != nil && !errors.Is(err, mygo.ErrSecretNotFound) {
			t.Error(err)
		}
	})
	got, err := store.Get(key)
	if err != nil || !bytes.Equal(value, got) {
		t.Fatal("keychain mismatch", err)
	}
	clear(got)
	if err := store.Delete(key); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get(key); !errors.Is(err, mygo.ErrSecretNotFound) {
		t.Fatal("entry was not removed", err)
	}
}

func testApp(t *testing.T) *application {
	t.Helper()
	dir := t.TempDir()
	a := &application{dir: dir, prefsPath: filepath.Join(dir, "settings.json"), profiles: []profile.Profile{
		{Path: "alpha.ini", Name: "甲", Gateway: "vpn.example.org:443", User: "tester"},
		{Path: "beta.ini", Name: "乙", Gateway: "vpn.example.net:443"},
	}}
	var err error
	a.prefs, err = loadPrefs(a.prefsPath)
	if err != nil {
		t.Fatal(err)
	}
	a.selectProfile(0)
	return a
}

func TestWindow(t *testing.T) {
	a := testApp(t)
	a.form.Proxy = false
	tt := ui.NewTester(a.view, 796, 574)
	click := func(name string) {
		t.Helper()
		if err := tt.Click(name); err != nil {
			t.Fatal(err)
		}
	}
	if !tt.HasText("甲") || !tt.HasText("vpn.example.org:443") {
		t.Fatal(tt.Texts())
	}
	click("本地代理")
	if !a.form.Proxy {
		t.Fatal("mode did not switch")
	}
	click("连接 VPN")
	if !tt.HasText("请输入 VPN 密码") {
		t.Fatal(tt.Texts())
	}
	a.password = "test-secret"
	a.code = "otp-secret"
	tt.Frame()
	if entry, ok := tt.AccessByRole(ui.RoleTextField, "密码"); !ok || !entry.Password || entry.Value == a.password {
		t.Fatal("password field is not private")
	}
	click("高级设置")
	if !a.advanced || !tt.HasText("内网 DNS") {
		t.Fatal(tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	if a.advanced {
		t.Fatal("escape failed")
	}
	click("将密码保存到" + credentialStoreName)
	if !a.remember {
		t.Fatal("checkbox not selected")
	}
	a.saveForm()
	b, err := os.ReadFile(a.prefsPath)
	if err != nil || bytes.Contains(b, []byte(a.code)) || bytes.Contains(b, []byte(a.password)) {
		t.Fatal("preference leak or file error", err)
	}
	click("乙")
	if a.password != "" || a.code != "" || a.form.Username != "" || a.remember || a.index != 1 {
		t.Fatal("form leaked into next profile")
	}
	a.status = tunnel.Status{Stage: tunnel.Challenge, OTP: make(chan []byte, 1)}
	tt.Frame()
	if entry, ok := tt.AccessByRole(ui.RoleTextField, "验证码"); !ok || !entry.Password {
		t.Fatal("OTP field is not private")
	}
	a.selectProfile(0)
	if a.index != 1 {
		t.Fatal("profile switched during authentication")
	}
	a.code = "123456"
	click("验证并连接")
	if a.code != "" || a.status.Stage != tunnel.Authenticating {
		t.Fatal("OTP not submitted")
	}
}

func TestIdentity(t *testing.T) {
	a := testApp(t)
	a.prefs.Saved[a.request().Key()] = true
	for i := range 5 {
		r := a.request()
		*([]*string{&r.Gateway, &r.Username, &r.Domain, &r.Pin, &r.ServerName}[i]) = fmt.Sprintf("other%d", i)
		if a.prefs.Saved[r.Key()] {
			t.Fatal("credentials reused across identities", i)
		}
	}
}

func TestOptions(t *testing.T) {
	a := testApp(t)
	a.password = "never-persist"
	a.editOptions()
	a.draft.Domain = "new"
	a.discardOptions()
	if a.form.Domain != "" || a.password == "" {
		t.Fatal("cancel applied edits")
	}
	a.editOptions()
	a.draft.Pin = "bad pin"
	a.applyOptions()
	if a.message == "" || !a.advanced || a.form.Pin != "" {
		t.Fatal("bad pin accepted")
	}
	a.draft.Pin = ""
	a.draft.Domain = "new"
	a.applyOptions()
	if a.advanced || a.form.Domain != "new" || a.password != "" {
		t.Fatal("identity change retained password")
	}
	a.form.Proxy = true
	a.editOptions()
	a.draft.Port = "70000"
	a.applyOptions()
	if a.message == "" || a.form.Port == "70000" {
		t.Fatal("bad proxy port accepted")
	}
}

func TestEmptyAndDamaged(t *testing.T) {
	a := testApp(t)
	a.reload("")
	tt := ui.NewTester(a.view, 710, 520)
	tt.SetDark(true)
	if !tt.HasText("选择配置文件…") {
		t.Fatal(tt.Texts())
	}
	if err := os.WriteFile(filepath.Join(a.dir, "invalid.ini"), []byte("[GLOBAL]\n"), 0600); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyR)
	if a.current().Problem == "" || tt.HasText("连接 VPN") {
		t.Fatal("unsafe configuration was enabled")
	}
}
