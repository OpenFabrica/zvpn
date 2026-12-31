package main

import (
	_ "embed"
	"log"
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"zvpn/internal/tunnel"
)

//go:embed resources/tray.png
var offlineIcon []byte

//go:embed resources/online.png
var onlineIcon []byte

//go:embed resources/tray-light.png
var offlineLightIcon []byte

//go:embed resources/online-light.png
var onlineLightIcon []byte

var stateNames = []string{"未连接", "正在认证", "等待验证码", "正在配置", "已连接", "正在断开"}

func (a *application) show() {
	if a.win.IsMinimized() {
		a.win.Restore()
	}
	a.win.Show()
	a.win.Focus()
	a.win.Invalidate()
}

func (a *application) installTray() {
	tray, err := mygo.NewTray(mygo.TrayOptions{Icon: offlineIcon, IconIsTemplate: true, ToolTip: "ZVPN"})
	if err != nil {
		log.Printf("菜单栏不可用: %v", err)
		return
	}
	a.tray = tray
	a.syncTray()
	tray.OnAppearanceChange(a.syncTray)
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) { tray.Destroy() })
}

func (a *application) syncTray() {
	if a.tray == nil {
		return
	}
	state := a.status.Stage
	label := "ZVPN · " + stateNames[state]
	if a.busy() {
		label += " · " + a.current().Name
	}
	icon, lightIcon := offlineIcon, offlineLightIcon
	if state == tunnel.Connected {
		icon, lightIcon = onlineIcon, onlineLightIcon
	}
	if runtime.GOOS == "windows" && a.tray.Dark() {
		icon = lightIcon
	}
	if err := a.tray.SetIcon(icon, true); err != nil {
		log.Printf("更新菜单栏图标失败: %v", err)
	}
	a.tray.SetToolTip(label)
	stop := "取消连接"
	if state == tunnel.Connected {
		stop = "断开连接"
	}
	a.tray.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
		{Label: label, Disabled: true}, mygo.Separator(),
		{Label: "显示 ZVPN", Click: func(*mygo.MenuItem, *mygo.Window) { a.show() }},
		{Label: stop, Hidden: !a.busy() || state == tunnel.Stopping, Click: func(*mygo.MenuItem, *mygo.Window) { a.stop(); a.win.Invalidate() }},
		mygo.Separator(), a.aboutMenuItem(), updater.MenuItem(),
		mygo.Separator(), {Role: mygo.RoleQuit, Label: "退出 ZVPN"},
	}))
}
