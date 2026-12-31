package main

import (
	"net/netip"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"zvpn/internal/tunnel"
)

func TestTrafficRecord(t *testing.T) {
	session := &trafficSession{}
	for _, step := range []struct{ total, perSecond trafficReading }{
		{trafficReading{1000, 200}, trafficReading{1000, 200}},
		{trafficReading{5000, 200}, trafficReading{4000, 0}},
		{trafficReading{5000, 200}, trafficReading{0, 0}},
	} {
		session.record(step.total)
		if session.total != step.total || session.perSecond != step.perSecond {
			t.Fatalf("total %+v, per second %+v, want %+v", session.total, session.perSecond, step)
		}
	}
}

func TestTrafficText(t *testing.T) {
	for bytes, want := range map[uint64]string{0: "0 B", 1023: "1023 B", 1536: "1.50 KB", 20480: "20.0 KB", 400 << 20: "400 MB"} {
		if got := amountText(bytes); got != want {
			t.Errorf("%d: %q, want %q", bytes, got, want)
		}
	}
	if rateText(0) != "此刻空闲" || rateText(1536) != "1.50 KB/s" {
		t.Error(rateText(0), rateText(1536))
	}
	if rateLevel(0) != 0 || rateLevel(1) <= 0 || rateLevel(1<<40) != 1 || rateLevel(10<<10) >= rateLevel(1<<20) {
		t.Error("lane level does not follow the rate")
	}
}

func TestSidebarCollapse(t *testing.T) {
	a := testApp(t)
	tt := ui.NewTester(a.view, 820, 580)
	settle := func() { tt.Frame(); tt.Advance(time.Second); tt.Frame() }
	expectSidebar := func(shown bool) {
		t.Helper()
		settle()
		if _, ok := tt.Access("乙"); ok != shown {
			t.Fatalf("sidebar shown %t, want %t", ok, shown)
		}
	}
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	connect := func() {
		a.session = &trafficSession{}
		a.status = tunnel.Status{Stage: tunnel.Connected, Since: time.Now()}
	}
	disconnect := func() { a.status, a.session = tunnel.Status{}, nil }
	expectSidebar(true)
	connect()
	expectSidebar(false)
	click("展开侧栏")
	expectSidebar(true)
	disconnect()
	expectSidebar(true)
	connect()
	expectSidebar(false)
	disconnect()
	expectSidebar(true)
	tt.Key(sidebarShortcutModifiers, sidebarShortcutKey)
	expectSidebar(false)
	connect()
	disconnect()
	expectSidebar(false)
	click("展开侧栏")
	expectSidebar(true)
}

func connectedApp(t *testing.T, routes, skipped int) *application {
	t.Helper()
	a := testApp(t)
	a.session = &trafficSession{}
	a.session.record(trafficReading{down: 3 << 20, up: 7936})
	a.session.record(trafficReading{down: 5 << 20, up: 7936})
	a.status = tunnel.Status{Stage: tunnel.Connected, Address: "10.253.247.221", Endpoint: "utun8", Since: time.Now().Add(-765 * time.Second), Skipped: skipped}
	for i := range routes {
		a.status.Routes = append(a.status.Routes, netip.PrefixFrom(netip.AddrFrom4([4]byte{10, byte(i), 0, 0}), 16))
	}
	return a
}

func TestConnectedWindow(t *testing.T) {
	a := connectedApp(t, 7, 2)
	a.form.Proxy = false
	a.status.Warning = "密码未能保存到系统"
	tt := ui.NewTester(a.view, 710, 520)
	for _, text := range []string{"5.00 MB", "2.00 MB/s", "7.75 KB", "此刻空闲", "00:12:45", "10.253.247.221", "utun8", "10.0.0.0/16", "10.6.0.0/16", "跳过 2 条", "密码未能保存到系统"} {
		if !tt.HasText(text) {
			t.Errorf("missing %q in %q", text, tt.Texts())
		}
	}
	if err := tt.Click("断开连接"); err != nil {
		t.Fatal(err)
	}
}

func TestRouteOverflow(t *testing.T) {
	a := connectedApp(t, 40, 0)
	tt := ui.NewTester(a.view, 820, 580)
	if !tt.HasText("10.5.0.0/16") || tt.HasText("10.6.0.0/16") || tt.HasText("跳过 0 条") {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("另有 34 条"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("分流网段 40 条") || !tt.HasText("10.6.0.0/16") {
		t.Fatal("route list did not open", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	if a.session.showsAllRoutes {
		t.Fatal("escape did not close the route list")
	}
	a.status.Routes = nil
	tt.Frame()
}

func TestConnectedLayoutSwitch(t *testing.T) {
	a := connectedApp(t, 40, 2)
	a.form.Proxy = false
	tt := ui.NewTester(a.view, 710, 520)
	click := func(name string) {
		t.Helper()
		if err := tt.Click(name); err != nil {
			t.Fatal(err)
		}
	}
	if !tt.HasText(deviceName) || tt.HasText("网络与路由") {
		t.Fatal("route map is not the default", tt.Texts())
	}
	click("清单")
	for _, text := range []string{"ZVPN · 系统分流", "高吞吐传输中", "5.00 MB", "当前 2.00 MB/s", "此刻空闲", "网络接口", "40 条，跳过 2 条"} {
		if !tt.HasText(text) {
			t.Errorf("missing %q in %q", text, tt.Texts())
		}
	}
	if tt.HasText(deviceName) {
		t.Error("route map still shown")
	}
	click("展开列表")
	if !tt.HasText("10.39.0.0/16") {
		t.Error("route list did not open", tt.Texts())
	}
	saved, err := loadPrefs(a.prefsPath)
	if err != nil || saved.ConnectedLayout != listLayout {
		t.Fatal("layout was not saved", saved.ConnectedLayout, err)
	}
	click("通路图")
	if a.session.showsAllRoutes || !tt.HasText("另有 34 条") {
		t.Fatal("route map did not return with a closed list", tt.Texts())
	}
}

func TestAboutWindow(t *testing.T) {
	a := testApp(t)
	a.updates = updateSettings{checksAutomatically: true, availableVersion: "0.4.0"}
	tt := ui.NewTester(a.about, aboutWindowWidth, aboutWindowHeight)
	for _, text := range []string{"发现新版本 0.4.0", "查看更新", "自动下载并安装", "@daveylan2", "OpenFabrica/zvpn"} {
		if !tt.HasText(text) {
			t.Errorf("missing %q in %q", text, tt.Texts())
		}
	}
	for _, label := range []string{"作者的 X @daveylan2", "GitHub OpenFabrica/zvpn", "点个 Star"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	if opened := tt.OpenedURLs(); !slices.Equal(opened, []string{authorURL, repositoryURL, repositoryURL}) {
		t.Fatal(opened)
	}
	now := time.Date(2026, 12, 31, 18, 0, 0, 0, time.Local)
	for settings, want := range map[updateSettings]string{
		{}:                                    "尚未检查更新",
		{lastCheck: now.Add(-time.Hour)}:      "上次检查：今天 17:00",
		{lastCheck: now.Add(-24 * time.Hour)}: "上次检查：2026-12-30 18:00",
	} {
		if got := settings.summary(now); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}
