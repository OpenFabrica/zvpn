package main

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
)

func (a *application) aboutMenuItem() *mygo.MenuItem {
	return &mygo.MenuItem{Label: "关于 ZVPN", Click: func(*mygo.MenuItem, *mygo.Window) { a.showAbout() }}
}

func (a *application) installMenu() {
	mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
		{Label: "ZVPN", Submenu: []*mygo.MenuItem{
			a.aboutMenuItem(), updater.MenuItem(), mygo.Separator(),
			{Role: mygo.RoleServices}, mygo.Separator(),
			{Role: mygo.RoleHide}, {Role: mygo.RoleHideOthers}, {Role: mygo.RoleUnhide}, mygo.Separator(),
			{Role: mygo.RoleQuit},
		}},
		{Role: mygo.RoleFileMenu}, {Role: mygo.RoleEditMenu}, {Role: mygo.RoleViewMenu}, {Role: mygo.RoleWindowMenu},
	}))
}
