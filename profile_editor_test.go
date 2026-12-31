package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"zvpn/internal/tunnel"
)

func TestProfileWindow(t *testing.T) {
	a := testApp(t)
	path := filepath.Join(a.dir, "示例.ini")
	raw := "[GLOBAL]\niConnectionType=1\nGatewayAddress=vpn.example.org\nGatewayPort=443\nTunnelMode=2\nDescription=测试\n"
	if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	a.reload(path)
	a.password = "draft-secret"
	a.form.Pin = strings.Repeat("b", 64)
	a.form.Username = "tester"
	a.remember = true
	tt := ui.NewTester(a.view, 710, 520)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	click("编辑配置")
	if a.editor == nil || a.editor.Mode != 2 || a.editor.Description != "测试" {
		t.Fatal(tt.Texts())
	}
	if save, ok := tt.Access("保存配置"); !ok || !save.Disabled {
		t.Fatal("save-without-changes enabled")
	}
	if name, ok := tt.AccessByRole(ui.RoleTextField, "连接名称"); !ok || !name.ReadOnly {
		t.Fatal("name must not rename source")
	}
	click("路由覆盖")
	tt.Key(ui.Cmd, ui.KeyR)
	if a.editor == nil || !a.editor.Cover {
		t.Fatal("refresh discarded edits")
	}
	tt.Key(0, ui.KeyEscape)
	if a.editor != nil {
		t.Fatal("escape failed")
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != raw {
		t.Fatal("cancel touched file")
	}
	tt.SetDark(true)
	click("编辑配置")
	a.editor.Port = "0"
	tt.Frame()
	click("保存配置")
	if a.message == "" || a.editor == nil {
		t.Fatal("lost validation error or edits")
	}
	a.editor.Port = "8443"
	a.editor.Description = "新描述"
	a.editor.Host = "new.example.org"
	a.editor.Mode = 0
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyS)
	if a.editor != nil || a.request().Gateway != "new.example.org:8443" || a.form.Pin != "" || a.password != "" || a.remember || a.current().Mode != "0" {
		t.Fatal("retained old credentials or endpoint", a.message)
	}
	if !tt.HasText("新描述") || !tt.HasText("new.example.org:8443") {
		t.Fatal(tt.Texts())
	}
	a.reload(path)
	if a.request().Gateway != "new.example.org:8443" {
		t.Fatal("new endpoint not durable")
	}
	tt.Frame()
	click("编辑配置")
	click("载入上次备份")
	if a.editor.Host != "vpn.example.org" || a.editor.Port != "443" || a.current().Gateway != "new.example.org:8443" {
		t.Fatal("backup must be a draft")
	}
	click("返回")
	a.reload(path)
	if a.current().Gateway != "new.example.org:8443" {
		t.Fatal("restore cancel overwrote source")
	}
	a.status.Stage = tunnel.Connected
	a.editProfile()
	if a.editor != nil {
		t.Fatal("active session allowed editing")
	}
}

func TestConsentBeforePin(t *testing.T) {
	a := testApp(t)
	_, cancel := context.WithCancel(t.Context())
	defer cancel()
	r := &tunnel.Report{Name: "Test gateway", Pin: strings.Repeat("d", 64), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), Compatibility: true}
	a.probe = &inspection{cancel: cancel, result: r}
	a.password = "entered"
	tt := ui.NewTester(a.view, 796, 574)
	if item, ok := tt.Access("信任并保存到 ZVPN"); !ok || !item.Disabled {
		t.Fatal("trust button must start disabled")
	}
	a.trustGateway()
	if a.form.Pin != "" || a.probe == nil {
		t.Fatal("trust without explicit confirmation")
	}
	if err := tt.Click("我已通过独立渠道核对完整指纹"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("信任并保存到 ZVPN"); err != nil {
		t.Fatal(err)
	}
	if a.form.Pin != r.Pin || !a.form.Compatibility || a.password != "" || a.probe != nil {
		t.Fatal("confirmation did not take effect")
	}
	p, err := loadPrefs(a.prefsPath)
	if err != nil || p.Settings["alpha.ini|vpn.example.org:443"].Pin != r.Pin {
		t.Fatal("missing saved gateway setting", err)
	}
	a.selectProfile(1)
	if a.form.Pin != "" || a.form.Compatibility {
		t.Fatal("trust carried to another address")
	}
}
