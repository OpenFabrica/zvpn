package main

import (
	_ "embed"
	"log"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/ui"
)

const (
	authorAccount     = "@daveylan2"
	authorURL         = "https://x.com/daveylan2"
	repositoryName    = "OpenFabrica/zvpn"
	repositoryURL     = "https://github.com/" + repositoryName
	aboutWindowWidth  = 400
	aboutWindowHeight = 512
)

var (
	//go:embed resources/icon.png
	appIconPNG []byte
	//go:embed resources/brands/x.svg
	xLogoSVG []byte
	//go:embed resources/brands/github.svg
	githubLogoSVG []byte

	appIcon    = mustDecodeImage(appIconPNG)
	xLogo      = mustDecodeImage(xLogoSVG)
	githubLogo = mustDecodeImage(githubLogoSVG)
)

func mustDecodeImage(encoded []byte) ui.ImageSource {
	image, err := ui.DecodeImage(encoded)
	if err != nil {
		log.Fatal(err)
	}
	return image
}

type updateSettings struct {
	checksAutomatically, downloadsAutomatically bool
	lastCheck                                   time.Time
	availableVersion                            string
}

func (a *application) syncUpdateSettings() {
	a.updates = updateSettings{
		checksAutomatically:    updater.AutomaticChecks(),
		downloadsAutomatically: updater.AutomaticDownloads(),
		lastCheck:              updater.LastCheck(),
		availableVersion:       updater.AvailableVersion(),
	}
	a.win.Invalidate()
	if a.aboutWindow != nil {
		a.aboutWindow.Invalidate()
	}
}

func (a *application) showAbout() {
	if a.aboutWindow != nil {
		a.aboutWindow.Show()
		a.aboutWindow.Focus()
		return
	}
	a.syncUpdateSettings()
	a.aboutWindow = mygo.NewWindow(mygo.WindowOptions{
		Title: "关于 ZVPN", Width: aboutWindowWidth, Height: aboutWindowHeight, TitleBarStyle: mygo.TitleBarHiddenInset,
		DisableResize: true, DisableMinimize: true, DisableMaximize: true, DisableFullScreen: true, Content: ui.View(a.about),
	})
	a.aboutWindow.OnClosed(func() { a.aboutWindow = nil })
}

func versionText(version string) string {
	if version == "" {
		return "开发版本"
	}
	return "版本 " + version
}

func (s updateSettings) summary(now time.Time) string {
	switch {
	case s.availableVersion != "":
		return "发现新版本 " + s.availableVersion
	case s.lastCheck.IsZero():
		return "尚未检查更新"
	case s.lastCheck.Local().Format(time.DateOnly) == now.Local().Format(time.DateOnly):
		return "上次检查：今天 " + s.lastCheck.Local().Format("15:04")
	default:
		return "上次检查：" + s.lastCheck.Local().Format("2006-01-02 15:04")
	}
}

func (a *application) about(c *ui.Context) {
	p := style(c)
	ui.Column(c).Fill().Background(c.Theme().Background).Children(func() {
		ui.Box(c).Height(36).Shrink(0).DragWindow()
		ui.Column(c).Grow(1).Padding(0, 24, 24, 24).Gap(14).Children(func() {
			ui.Column(c).AlignItems(ui.Center).Gap(4).Padding(0, 0, 4, 0).Children(func() {
				ui.Image(c, appIcon).Size(76, 76).AccessHidden(true)
				ui.Text(c, "ZVPN").FontSize(21).FontWeight(700).Role(ui.RoleHeading)
				ui.Text(c, versionText(mygo.App.Version())).FontSize(12).TextColor(p.muted).FontFeatures("tnum").Selectable()
			})
			a.updateCard(c, p)
			card(c, p, func() {
				aboutLink(c, p, xLogo, "作者的 X", authorAccount, authorURL)
				divider(c)
				aboutLink(c, p, githubLogo, "GitHub", repositoryName, repositoryURL)
			}).Padding(0).Gap(0)
			starInvitation(c, p)
		})
	})
}

func (a *application) updateCard(c *ui.Context, p colors) {
	row := func(content func()) { ui.Row(c).MinHeight(44).PaddingX(16).Gap(12).Children(content) }
	toggle := func(label string, isOn *bool, save func(bool)) {
		row(func() {
			ui.Text(c, label).Grow(1).MinWidth(0)
			ui.Switch(c, isOn).Label(label).OnChange(func() { save(*isOn) })
		})
	}
	card(c, p, func() {
		row(func() {
			summary := ui.Text(c, a.updates.summary(c.Now())).Grow(1).MinWidth(0).FontFeatures("tnum")
			if a.updates.availableVersion == "" {
				ui.Button(c, "检查更新").Height(28).OnClick(updater.CheckForUpdates)
				return
			}
			summary.FontWeight(600).TextColor(p.accent)
			ui.PrimaryButton(c, "查看更新").Height(28).OnClick(updater.CheckForUpdates)
		})
		divider(c)
		toggle("自动检查更新", &a.updates.checksAutomatically, updater.SetAutomaticChecks)
		if a.updates.checksAutomatically {
			divider(c)
			toggle("自动下载并安装", &a.updates.downloadsAutomatically, updater.SetAutomaticDownloads)
		}
	}).Padding(0).Gap(0)
}

func aboutLink(c *ui.Context, p colors, logo ui.ImageSource, label, name, url string) {
	link := ui.ButtonBase(c.Key(url)).Label(label + " " + name).Role(ui.RoleLink).Height(44).PaddingX(16).Gap(10).Radius(9).Tooltip(url).Cursor(ui.CursorPointer).OnClick(func() { c.OpenURL(url) })
	highlightOnHover(link, c.Theme().SurfaceHover)
	link.Children(func() {
		ui.Image(c, logo).Size(16, 16).TextColor(c.Theme().Text)
		ui.Text(c, label)
		ui.Spacer(c)
		ui.Text(c, name).TextColor(p.accent)
		symbol(c, "arrow.up.right", 11, p.muted)
	})
}

func starInvitation(c *ui.Context, p colors) {
	ui.Row(c).Padding(12, 12, 12, 16).Gap(12).Radius(10).Background(p.selected).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, "觉得好用？").FontWeight(600)
			ui.Text(c, "欢迎到 GitHub 点个 Star").FontSize(12).TextColor(p.muted)
		})
		star := ui.ButtonBase(c.Key("star")).Label("点个 Star").Height(32).PaddingX(14).Gap(6).Radius(7).Background(c.Theme().Accent).Cursor(ui.CursorPointer).OnClick(func() { c.OpenURL(repositoryURL) })
		highlightOnHover(star, c.Theme().AccentHover)
		star.Children(func() {
			symbol(c, "star.fill", 12, c.Theme().AccentText)
			ui.Text(c, "点个 Star").FontWeight(600).TextColor(c.Theme().AccentText)
		})
	})
}
