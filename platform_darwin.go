package main

import "github.com/egoist/mygo/ui"

const (
	credentialStoreName  = "钥匙串"
	deviceName           = "这台 Mac"
	commandKeyLabel      = "⌘"
	sidebarShortcutLabel = "⌃⌘S"
	sidebarShortcutKey   = ui.KeyS
)

var sidebarShortcutModifiers = ui.Ctrl | ui.Cmd
