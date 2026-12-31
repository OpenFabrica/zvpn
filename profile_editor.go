package main

import (
	"path/filepath"
	"slices"

	"github.com/egoist/mygo/ui"
	"zvpn/internal/profile"
)

func (a *application) backupDir() string { return filepath.Join(filepath.Dir(a.prefsPath), "Backups") }

func (a *application) editProfile() {
	if a.locked() || a.advanced || len(a.profiles) == 0 {
		return
	}
	a.notice, a.message = "", ""
	e, err := profile.Edit(a.current().Path)
	if err != nil {
		a.message = err.Error()
		return
	}
	a.editor = e
	if f, ok := e.Previous(a.backupDir()); ok {
		a.previous = &f
	}
}

func (a *application) cancelProfile() {
	a.editor = nil
	a.previous = nil
	a.message = ""
}

func (a *application) saveProfile() {
	if a.editor == nil || a.busy() || !a.editor.Changed() {
		return
	}
	if err := a.editor.Save(a.backupDir()); err != nil {
		a.message = err.Error()
		return
	}
	old := a.current()
	a.cancelProfile()
	// Reload from the on-disk representation immediately. A new gateway gets
	// independent TLS settings and must never inherit an entered password.
	updated := profile.Read(old.Path)
	updated.User, updated.Last = old.User, old.Last
	a.profiles[a.index] = updated
	if old.Gateway != updated.Gateway {
		a.selectProfile(a.index)
		a.remember = false
	}
	a.notice = "已保存到 " + filepath.Base(old.Path)
}

func (a *application) profileEditor(c *ui.Context, p colors) {
	e, current := a.editor, a.current()
	page(c, "edit-profile", func() {
		card(c, p, func() {
			formRow(c, "连接名称", func() {
				input(c, "连接名称", "", &current.Name).ReadOnly(true).TextColor(p.muted).Background(p.side).Tooltip(current.Path)
			})
			field(c, "描述信息", "选填", &e.Description)
			formRow(c, "远程网关", func() {
				ui.Row(c).Gap(8).Children(func() {
					input(c, "远程网关地址", "IP 地址或域名", &e.Host).Grow(1).MinWidth(0)
					input(c, "端口", "443", &e.Port).Width(84)
				})
				if addr, err := e.Endpoint(); err == nil && addr != current.Gateway {
					hint(c, "网关将变更。请核对新地址，保存后需重新输入密码。")
				}
			})
			formRow(c, "隧道模式", func() {
				modes := []string{"可靠传输模式", "快速传输模式", "自适应模式"}
				selected := modes[e.Mode]
				ui.Select(c.Key("mode"), &selected, modes).Label("隧道模式").Height(34).OnChange(func() {
					if i := slices.Index(modes, selected); i >= 0 {
						e.Mode = i
					}
				})
			})
			formRow(c, "", func() {
				ui.Row(c).Gap(24).Height(28).Children(func() {
					ui.Checkbox(c, &e.Cover, "路由覆盖").Tooltip("仅影响 UniVPN。ZVPN 保留本地直连网段。")
					ui.Checkbox(c, &e.GM, "国密算法").Tooltip("国密连接需要使用原客户端。")
				})
				if e.GM || e.Mode == 1 {
					ui.Text(c, "可以保存此配置。快速传输和国密连接需要使用 UniVPN。").FontSize(12).TextColor(c.Theme().Warning)
				} else if e.Cover {
					hint(c, "UniVPN 可能覆盖同网段本地路由。ZVPN 仍优先保留本地网络。")
				}
			})
		})
		if a.previous != nil {
			ui.Row(c).Children(func() {
				action(c, "arrow.uturn.backward", "载入上次备份", p.accent, e.Changed(), func() {
					e.Fields = *a.previous
					a.message = ""
				}).Tooltip("仅填入表单，保存后才会写回")
			})
		}
	})
	a.footer(c, p, "写入 "+filepath.Base(current.Path)+"，保存前自动备份", func() {
		ui.PrimaryButton(c, "保存配置").Height(34).PaddingX(18).FontWeight(600).Disabled(!e.Changed()).OnClick(a.saveProfile).Tooltip("保存到原文件  " + commandKeyLabel + "S")
	})
}
