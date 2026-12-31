package main

import (
	"fmt"
	"slices"
	"time"

	"github.com/egoist/mygo/plugins/sfsymbols"
	"github.com/egoist/mygo/ui"
	"zvpn/internal/tunnel"
)

func symbol(c *ui.Context, name string, size float32, color ui.Color) {
	sfsymbols.Symbol(c, name).Size(size).Weight(sfsymbols.Medium).Color(color).Fallback(symbolFallbacks[name])
}

type colors struct {
	side, track, raised, selected, card     ui.Color
	accent, muted, faint, outline, idle     ui.Color
	download, upload                        ui.Color
	bannerTop, bannerBottom, bannerChip     ui.Color
	onBanner, onBannerMuted                 ui.Color
	bannerButton, bannerButtonHover         ui.Color
	bannerButtonPressed, bannerButtonBorder ui.Color
}

func style(c *ui.Context) colors {
	theme := *c.Theme()
	p := colors{
		side: ui.Hex("#e9edf2"), track: ui.Hex("#e3e8ef"), selected: ui.Hex("#dde8fd"), card: ui.Hex("#ffffff"),
		accent: ui.Hex("#1a54cc"), muted: ui.Hex("#5b6472"), raised: ui.Hex("#ffffff"), outline: ui.Hex("#b9c3d0"), idle: ui.Hex("#c6d0dd"), faint: ui.Hex("#cdd4de"),
		download: ui.Hex("#1f5fe0"), upload: ui.Hex("#12999a"),
		bannerTop: ui.Hex("#1f5fe0"), bannerBottom: ui.Hex("#1b54cc"), bannerChip: ui.RGBA(255, 255, 255, 0.18),
		onBanner: ui.Hex("#ffffff"), onBannerMuted: ui.Hex("#e6efff"),
		bannerButton: ui.RGBA(255, 255, 255, 0.16), bannerButtonHover: ui.RGBA(255, 255, 255, 0.25),
		bannerButtonPressed: ui.RGBA(255, 255, 255, 0.34), bannerButtonBorder: ui.RGBA(255, 255, 255, 0.36),
	}
	theme.Background = ui.Hex("#f4f6f9")
	theme.Border = ui.Hex("#d3dae3")
	theme.Text = ui.Hex("#141a24")
	theme.Surface = ui.Hex("#ffffff")
	theme.SurfaceHover = ui.Hex("#e3e8ef")
	theme.SurfacePressed = ui.Hex("#d6dde7")
	theme.Danger = ui.Hex("#b3261e")
	theme.Warning = ui.Hex("#8a5a00")
	theme.Accent = ui.Hex("#1f5fe0")
	theme.AccentHover = ui.Hex("#1a52c4")
	theme.AccentPressed = ui.Hex("#1646aa")
	if theme.Dark {
		p = colors{
			side: ui.Hex("#1f2329"), track: ui.Hex("#303641"), selected: ui.Hex("#263a5e"), card: ui.Hex("#252a32"),
			accent: ui.Hex("#8db4ff"), muted: ui.Hex("#a3acb9"), raised: ui.Hex("#4a5361"), outline: ui.Hex("#4f5968"), idle: ui.Hex("#434d5b"), faint: ui.Hex("#434b57"),
			download: ui.Hex("#4c86f5"), upload: ui.Hex("#22a69a"),
			bannerTop: ui.Hex("#2354bd"), bannerBottom: ui.Hex("#1d46a1"), bannerChip: ui.RGBA(255, 255, 255, 0.16),
			onBanner: ui.Hex("#ffffff"), onBannerMuted: ui.Hex("#dce8ff"),
			bannerButton: ui.RGBA(255, 255, 255, 0.14), bannerButtonHover: ui.RGBA(255, 255, 255, 0.24),
			bannerButtonPressed: ui.RGBA(255, 255, 255, 0.32), bannerButtonBorder: ui.RGBA(255, 255, 255, 0.32),
		}
		theme.Background = ui.Hex("#181b20")
		theme.Border = ui.Hex("#3b434f")
		theme.Text = ui.Hex("#eceff4")
		theme.Surface = ui.Hex("#1c2026")
		theme.SurfaceHover = ui.Hex("#303641")
		theme.SurfacePressed = ui.Hex("#3a414d")
		theme.Danger = ui.Hex("#ff8a80")
		theme.Warning = ui.Hex("#e2b45c")
		theme.Accent = ui.Hex("#2f6be6")
		theme.AccentHover = ui.Hex("#3f79ee")
		theme.AccentPressed = ui.Hex("#285dcb")
	}
	theme.TextMuted = p.muted
	theme.AccentText = ui.Hex("#ffffff")
	theme.InactiveAccent = theme.Accent
	theme.Focus = p.accent
	theme.Radius = 7
	theme.FontSize = 13
	c.SetTheme(&theme)
	return p
}

func action(c *ui.Context, icon, label string, color ui.Color, disabled bool, fn func()) ui.Element {
	b := ui.ButtonBase(c.Key(label)).Label(label).Height(28).PaddingX(8).Radius(6).Gap(6).Disabled(disabled).Cursor(ui.CursorPointer).OnClick(fn)
	if b.Hovered() && !disabled {
		b.Background(c.Theme().SurfaceHover)
	}
	b.Children(func() {
		if icon != "" {
			symbol(c, icon, 14, color)
		}
		ui.Text(c, label).TextColor(color)
	})
	return b
}

func divider(c *ui.Context) {
	ui.Box(c).FillWidth().Height(1).Background(c.Theme().Border)
}

func highlightOnHover(button ui.Element, color ui.Color) {
	if button.Hovered() {
		button.Background(color)
	}
}

func iconButton(c *ui.Context, key, label, icon string, size float32, color, hoverColor ui.Color, onClick func()) ui.Element {
	button := ui.ButtonBase(c.Key(key)).Label(label).Size(iconButtonSize, iconButtonSize).Radius(6).OnClick(onClick)
	highlightOnHover(button, hoverColor)
	button.Children(func() { symbol(c, icon, size, color) })
	return button
}

func card(c *ui.Context, p colors, content func()) ui.Element {
	return ui.Column(c).FillWidth().Gap(14).Padding(20).Radius(10).Background(p.card).Border(1, c.Theme().Border).Shadow(0, 1, 3, 0, ui.RGBA(20, 35, 65, 0.08)).Children(content)
}

func segments(c *ui.Context, p colors, name string, chosen *int, labels []string, changed func()) ui.Element {
	group := ui.SegmentedBase(c, chosen, len(labels))
	group.Track.Label(name).Padding(2).Radius(8).Background(p.track).AlignItems(ui.Stretch).OnChange(changed).Children(func() {
		for i, label := range labels {
			segment := group.Segment(i).Label(label).Grow(1).Basis(0).Radius(6)
			color, weight := p.muted, 450
			if i == *chosen {
				segment.Background(p.raised).Shadow(0, 1, 3, 0, ui.RGBA(20, 35, 65, 0.18))
				color, weight = c.Theme().Text, 600
			}
			segment.Children(func() { ui.Text(c, label).FontSize(12).FontWeight(weight).TextColor(color) })
		}
	})
	return group.Track
}

func formRow(c *ui.Context, label string, control func()) {
	ui.Row(c).AlignItems(ui.Start).Gap(14).Children(func() {
		ui.Text(c, label).Width(72).Shrink(0).Padding(7, 0, 0, 0).TextColor(c.Theme().TextMuted)
		ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(control)
	})
}

func hint(c *ui.Context, text string) {
	ui.Text(c, text).FontSize(12).LineHeight(1.4).TextColor(c.Theme().TextMuted)
}

func field(c *ui.Context, label, placeholder string, value *string) {
	formRow(c, label, func() { input(c, label, placeholder, value) })
}

func input(c *ui.Context, label, placeholder string, value *string) ui.Element {
	return ui.TextInput(c.Key(label), value).Label(label).Height(34).PaddingX(10).Placeholder(placeholder)
}

func page(c *ui.Context, key string, content func()) {
	ui.Scroll(c.Key(key)).Grow(1).Padding(2, 28, 20, 28).Children(func() {
		ui.Column(c).FillWidth().Gap(14).Children(content)
	})
}

func (a *application) footer(c *ui.Context, p colors, note string, button func()) {
	divider(c)
	ui.Column(c).Background(p.card).Padding(12, 28, 14, 28).Gap(10).Children(func() {
		a.messages(c, p)
		ui.Row(c).Gap(14).Children(func() {
			ui.Text(c, note).FontSize(12).TextColor(p.muted).Grow(1).MinWidth(0).MaxLines(1).Tooltip(note)
			button()
		})
	})
}

func (a *application) messages(c *ui.Context, p colors) {
	line := func(icon, text string, color ui.Color, role ui.Role) {
		ui.Row(c).AlignItems(ui.Start).Gap(8).Role(role).Children(func() {
			symbol(c, icon, 15, color)
			ui.Text(c, text).FontWeight(500).LineHeight(1.4).TextColor(color).Grow(1).MinWidth(0)
		})
	}
	if a.message != "" {
		line("exclamationmark.circle", a.message, c.Theme().Danger, ui.RoleAlert)
	} else if a.notice != "" {
		line("checkmark", a.notice, p.accent, ui.RoleStatus)
	}
	if a.status.Warning != "" {
		line("exclamationmark.triangle", a.status.Warning, c.Theme().Warning, ui.RoleStatus)
	}
}

func (a *application) view(c *ui.Context) {
	p := style(c)
	c.OnWindowShortcut(ui.Cmd, ui.KeyO, a.add)
	c.OnWindowShortcut(ui.Cmd, ui.KeyR, func() { a.reload(a.current().Path) })
	if a.editor != nil {
		c.OnWindowShortcut(0, ui.KeyEscape, a.cancelProfile)
		c.OnWindowShortcut(ui.Cmd, ui.KeyS, a.saveProfile)
	} else if a.probe != nil {
		c.OnWindowShortcut(0, ui.KeyEscape, a.closeInspection)
	} else if a.advanced {
		c.OnWindowShortcut(0, ui.KeyEscape, a.discardOptions)
	}
	c.OnWindowShortcut(sidebarShortcutModifiers, sidebarShortcutKey, a.toggleSidebar)
	ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
		shownWidth := a.collapsibleSidebar(c, p)
		ui.Column(c).Grow(1).MinWidth(0).Background(c.Theme().Background).Children(func() {
			if len(a.profiles) == 0 {
				a.welcome(c, p)
				return
			}
			leadingInset := contentInset + (sidebarToggleLeft(c)+iconButtonSize+12-contentInset)*(1-shownWidth/sidebarWidth)
			if a.status.Stage == tunnel.Connected {
				windowWidth, _ := c.Size()
				a.connected(c, p, leadingInset, windowWidth-shownWidth)
				return
			}
			a.header(c, p, leadingInset)
			switch {
			case a.editor != nil:
				a.profileEditor(c, p)
			case a.probe != nil:
				a.inspectionView(c, p)
			case a.advanced:
				a.options(c, p)
			default:
				a.home(c, p)
			}
		})
		a.sidebarToggle(c, p)
	})
}

const (
	sidebarWidth   = 204
	iconButtonSize = 28
	contentInset   = 28
)

func (a *application) isSidebarShown() bool {
	if a.status.Stage == tunnel.Connected {
		return a.session.showsSidebar
	}
	return !a.hidesSidebar
}

func (a *application) toggleSidebar() {
	if a.status.Stage == tunnel.Connected {
		a.session.showsSidebar = !a.session.showsSidebar
		return
	}
	a.hidesSidebar = !a.hidesSidebar
}

func (a *application) collapsibleSidebar(c *ui.Context, p colors) (shownWidth float32) {
	target := float32(0)
	if a.isSidebarShown() {
		target = sidebarWidth
	}
	pane := ui.Row(c.Key("sidebar")).AlignItems(ui.Stretch).Justify(ui.End).Clip().Background(p.side)
	shownWidth = pane.Animate("width", target, 180*time.Millisecond)
	pane.Width(shownWidth)
	if shownWidth > 0 {
		pane.Children(func() {
			a.sidebar(c, p)
			ui.Box(c).Width(1).Shrink(0).Background(c.Theme().Border)
		})
	}
	return shownWidth
}

func sidebarToggleLeft(c *ui.Context) float32 { return c.TitleBar().Left + 8 }

func (a *application) sidebarToggle(c *ui.Context, p colors) {
	label := "展开侧栏"
	if a.isSidebarShown() {
		label = "收起侧栏"
	}
	iconButton(c, "sidebar-toggle", label, "sidebar.left", 15, p.muted, c.Theme().SurfacePressed, a.toggleSidebar).
		Absolute().Left(sidebarToggleLeft(c)).Top(12).Tooltip(label + "  " + sidebarShortcutLabel)
}

func (a *application) welcome(c *ui.Context, p colors) {
	ui.Box(c).Height(48).DragWindow()
	ui.Column(c).Grow(1).Center().Gap(12).Padding(0, 30, 48, 30).Children(func() {
		symbol(c, "folder.badge.plus", 38, p.accent)
		ui.Text(c, "打开 UniVPN 配置").FontSize(21).FontWeight(700)
		ui.Text(c, "选择已有的 .ini 文件即可开始，原文件会保留在原处。").TextColor(p.muted)
		a.messages(c, p)
		ui.PrimaryButton(c, "选择配置文件…").Height(34).OnClick(a.add)
	})
}

func (a *application) home(c *ui.Context, p colors) {
	page(c, fmt.Sprintf("%s-%d", a.current().Path, a.status.Stage), func() {
		a.messages(c, p)
		switch {
		case a.busy():
			card(c, p, func() { a.progress(c, p) })
		case a.current().Problem != "":
			ui.Text(c, a.current().Problem).FontWeight(500).TextColor(c.Theme().Danger)
		default:
			card(c, p, func() { a.login(c, p) })
		}
	})
}

func (a *application) stageColor(c *ui.Context, p colors) ui.Color {
	switch {
	case a.status.Stage == tunnel.Connected:
		return c.Theme().Accent
	case a.busy():
		return c.Theme().Warning
	default:
		return p.muted
	}
}

func dot(c *ui.Context, size float32, color ui.Color) {
	ui.Box(c).Size(size, size).Radius(size / 2).Background(color)
}

func (a *application) sidebar(c *ui.Context, p colors) {
	ui.Column(c).Width(sidebarWidth-1).Shrink(0).Padding(0, 10, 10, 10).Children(func() {
		ui.Box(c).Height(54).DragWindow()
		ui.Scroll(c).Grow(1).Gap(2).Children(func() {
			for i, item := range a.profiles {
				active := a.index == i
				row := ui.ButtonBase(c.Key(item.Path)).Label(item.Name).AccessSelected(active).Disabled(a.locked() && !active).Justify(ui.Start).PaddingX(10).Height(34).Radius(7).Gap(8).OnClick(func() {
					if !active {
						a.selectProfile(i)
					}
				})
				color, weight := c.Theme().Text, 450
				if active {
					row.Background(p.selected)
					color, weight = p.accent, 600
				} else if row.Hovered() {
					row.Background(c.Theme().SurfacePressed)
				}
				row.Children(func() {
					ui.Text(c, item.Name).FontWeight(weight).TextColor(color).Grow(1).MinWidth(0).MaxLines(1).Tooltip(item.Name)
					if active && a.busy() {
						dot(c, 8, a.stageColor(c, p))
					} else if item.Problem != "" {
						symbol(c, "exclamationmark.triangle", 13, c.Theme().Warning)
					}
				})
			}
		})
		ui.Row(c).Margin(10, 0, 0, 0).Children(func() {
			action(c, "plus", "打开配置", c.Theme().Text, a.locked(), a.add).Tooltip("打开 .ini 文件  " + commandKeyLabel + "O")
			ui.Spacer(c)
			action(c, "arrow.clockwise", "刷新", p.muted, a.locked(), func() { a.reload(a.current().Path) }).Tooltip("重新读取配置  " + commandKeyLabel + "R")
			a.aboutButton(c, p)
		})
	})
}

func (a *application) aboutButton(c *ui.Context, p colors) {
	label, color := "关于 ZVPN", p.muted
	if a.updates.availableVersion != "" {
		label, color = "关于 ZVPN，发现新版本 "+a.updates.availableVersion, p.accent
	}
	iconButton(c, "about", label, "info.circle", 14, color, c.Theme().SurfacePressed, a.showAbout).Tooltip(label).Cursor(ui.CursorPointer)
}

func (a *application) header(c *ui.Context, p colors, leadingInset float32) {
	current := a.current()
	subpage, closeSubpage := "", func() {}
	switch {
	case a.editor != nil:
		subpage, closeSubpage = "编辑配置", a.cancelProfile
	case a.probe != nil:
		subpage, closeSubpage = "检测网关", a.closeInspection
	case a.advanced:
		subpage, closeSubpage = "高级设置", a.discardOptions
	}
	topInset := float32(6)
	if c.TitleBar().Right > 0 {
		topInset = c.TitleBar().Height
	}
	ui.Row(c).Height(70+topInset).Padding(topInset, contentInset, 0, leadingInset).Gap(10).Children(func() {
		if subpage != "" {
			iconButton(c, "back", "返回", "chevron.left", 15, c.Theme().Text, c.Theme().SurfaceHover, closeSubpage).Margin(0, 0, 0, -8).Tooltip("返回  Esc")
		}
		ui.Column(c).Grow(1).MinWidth(0).FillHeight().Justify(ui.Center).Gap(3).DragWindow().Children(func() {
			if subpage != "" {
				ui.Text(c, subpage).FontSize(21).FontWeight(700).Role(ui.RoleHeading)
				ui.Text(c, current.Name).FontSize(12).TextColor(p.muted).MaxLines(1)
				return
			}
			ui.Text(c, current.Name).FontSize(21).FontWeight(700).Role(ui.RoleHeading).MaxLines(1).Tooltip(current.Name)
			ui.Row(c).Gap(6).Children(func() {
				dot(c, 8, a.stageColor(c, p))
				ui.Text(c, stateNames[a.status.Stage]).FontSize(12).FontWeight(600).Shrink(0).SingleLine()
				ui.Text(c, current.Gateway).FontSize(12).TextColor(p.muted).MinWidth(0).MaxLines(1).Tooltip(current.Gateway)
				if current.Description != "" {
					ui.Text(c, current.Description).FontSize(12).TextColor(p.muted).MinWidth(0).MaxLines(1).Tooltip(current.Description)
				}
			})
		})
		if subpage == "" && !a.busy() {
			ui.Row(c).Gap(2).Margin(0, -8, 0, 0).Children(func() {
				action(c, "", "编辑配置", p.muted, false, a.editProfile)
				action(c, "", "检测网关", p.muted, current.Gateway == "", a.inspectGateway)
				action(c, "", "高级设置", p.muted, false, a.editOptions)
			})
		}
	})
}

func (a *application) login(c *ui.Context, p colors) {
	formRow(c, "接入方式", func() {
		mode := 0
		if a.form.Proxy {
			mode = 1
		}
		segments(c, p, "接入方式", &mode, []string{"系统分流", "本地代理"}, func() { a.form.Proxy = mode == 1; a.message = "" }).Height(32)
		if a.form.Proxy {
			hint(c, "本机应用可通过 127.0.0.1:"+a.form.Port+" 使用 HTTP 或 SOCKS5。")
		} else {
			hint(c, "仅分流内网流量，保留本地路由。连接时需要管理员授权。")
		}
		if a.form.Compatibility {
			hint(c, "旧版登录会通过 HTTPS 发送本机网卡地址，网关可能记录含密码的请求地址。")
		}
	})
	field(c, "用户名", "输入 VPN 用户名", &a.form.Username)
	saved := a.stored()
	formRow(c, "密码", func() {
		placeholder := "输入 VPN 密码"
		if saved && a.remember {
			placeholder = "留空使用" + credentialStoreName + "中的密码"
		}
		password := input(c, "密码", placeholder, &a.password).Password().OnSubmit(a.connect)
		if a.focusesPassword {
			password.Focus()
			a.focusesPassword = false
		}
		ui.Row(c).Height(28).Children(func() {
			label := "将密码保存到" + credentialStoreName
			if saved && a.password == "" {
				label = "使用" + credentialStoreName + "中的密码"
			} else if saved {
				label = "更新" + credentialStoreName + "中的密码"
			}
			ui.Checkbox(c, &a.remember, label)
			ui.Spacer(c)
			if saved {
				action(c, "", "忘记密码", p.muted, false, a.forget)
			}
		})
	})
	formRow(c, "", func() {
		ui.PrimaryButton(c, "连接 VPN").Height(38).FontWeight(600).OnClick(a.connect)
	})
}

func (a *application) options(c *ui.Context, p colors) {
	page(c, "options", func() {
		card(c, p, func() {
			ui.Text(c, "分流范围").FontSize(14).FontWeight(650).Role(ui.RoleHeading)
			formRow(c, "内网网段", func() {
				input(c, "内网网段", "默认使用网关下发的私有网段", &a.draft.Destinations)
				hint(c, "填写 IP 或网段，多个用逗号分隔。")
			})
			if a.draft.Proxy {
				field(c, "代理端口", "10808", &a.draft.Port)
				field(c, "内网 DNS", "可选，填写分流范围内的 DNS 地址", &a.draft.DNS)
			}
			ui.Text(c, "网关校验").FontSize(14).FontWeight(650).Role(ui.RoleHeading).Margin(8, 0, 0, 0)
			field(c, "认证域", "默认使用网关主机名", &a.draft.Domain)
			field(c, "TLS 名称", "证书中的主机名，默认使用网关地址", &a.draft.ServerName)
			formRow(c, "证书指纹", func() {
				input(c, "证书指纹", "SHA-256", &a.draft.Pin)
				hint(c, "仅填写管理员提供的可信指纹。填写后改用指纹和有效期校验。")
			})
			formRow(c, "", func() {
				ui.Checkbox(c, &a.draft.Compatibility, "兼容旧版网关（TLS 1.2，需要已核对的指纹）")
			})
		})
		if slices.Contains(a.prefs.Files, a.current().Path) {
			ui.Row(c).Children(func() {
				action(c, "minus.circle", "从列表移除，保留原文件", p.muted, false, a.remove)
			})
		}
	})
	a.footer(c, p, "仅保存在 ZVPN，不改动原配置", func() {
		ui.PrimaryButton(c, "保存设置").Height(34).PaddingX(18).FontWeight(600).OnClick(a.applyOptions)
	})
}

type stepState int

const (
	stepPending stepState = iota
	stepWaiting
	stepRunning
	stepDone
)

func step(c *ui.Context, p colors, state stepState, label string, detail func()) {
	ui.Row(c).AlignItems(ui.Start).Gap(10).Children(func() {
		ui.Box(c).Size(20, 20).Center().Children(func() {
			switch state {
			case stepPending:
				dot(c, 7, p.faint)
			case stepWaiting:
				dot(c, 9, c.Theme().Accent)
			case stepRunning:
				ui.Spinner(c).FontSize(15).Label(label)
			case stepDone:
				symbol(c, "checkmark", 13, p.accent)
			}
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(8).Children(func() {
			text := ui.Text(c, label).LineHeight(1.5)
			if state == stepWaiting || state == stepRunning {
				text.FontWeight(600)
			} else {
				text.TextColor(p.muted)
			}
			if detail != nil {
				detail()
			}
		})
	})
}

func (a *application) progress(c *ui.Context, p colors) {
	login, setup := stepRunning, stepPending
	switch a.status.Stage {
	case tunnel.Stopping:
		step(c, p, stepRunning, "正在断开…", nil)
		return
	case tunnel.Challenge:
		login = stepDone
	case tunnel.Configuring:
		login, setup = stepDone, stepRunning
	}
	step(c, p, login, "验证网关和登录信息", nil)
	if a.status.Stage == tunnel.Challenge {
		step(c, p, stepWaiting, "输入验证码", func() {
			hint(c, "请输入短信或邮箱收到的验证码。")
			ui.Row(c).Gap(8).Children(func() {
				input(c, "验证码", "", &a.code).Password().Width(150).AutoFocus().OnSubmit(a.submitCode)
				ui.PrimaryButton(c, "验证并连接").Height(34).FontWeight(600).OnClick(a.submitCode)
			})
		})
	}
	if a.form.Proxy {
		step(c, p, setup, "启动本地代理", nil)
	} else {
		step(c, p, setup, "准备网络接口", func() {
			if setup == stepRunning {
				hint(c, "请按系统提示完成授权。")
			}
		})
	}
	ui.Row(c).Padding(0, 0, 0, 30).Children(func() {
		ui.Button(c, "取消连接").Height(34).OnClick(a.stop)
	})
}
