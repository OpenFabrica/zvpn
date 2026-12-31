package main

import (
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type connectedLayout int

const (
	mapLayout connectedLayout = iota
	listLayout
)

type connectedMetrics struct {
	inset, bannerPaddingX, bannerPaddingY, bannerTextSize, bannerGap, listPaddingX float32
	showsActivity                                                                  bool
}

func connectedMetricsFor(width float32) connectedMetrics {
	if width < 560 {
		return connectedMetrics{inset: 16, bannerPaddingX: 16, bannerPaddingY: 14, bannerTextSize: 18, bannerGap: 10, listPaddingX: 14}
	}
	return connectedMetrics{inset: 24, bannerPaddingX: 20, bannerPaddingY: 18, bannerTextSize: 21, bannerGap: 16, listPaddingX: 18, showsActivity: true}
}

func (a *application) connected(c *ui.Context, p colors, leadingInset, width float32) {
	metrics := connectedMetricsFor(width)
	a.connectedTopBar(c, p, metrics, leadingInset)
	ui.Column(c).Grow(1).MinHeight(0).Padding(2, metrics.inset, 20, metrics.inset).Gap(14).Children(func() {
		a.connectedBanner(c, p, metrics)
		a.messages(c, p)
		ui.Column(c).Grow(1).MinHeight(0).Gap(8).Children(func() {
			a.connectedLayoutSwitch(c, p)
			if a.prefs.ConnectedLayout == listLayout {
				a.connectionList(c, p, metrics.listPaddingX)
			} else {
				a.routeMap(c, p, width)
			}
		})
	})
}

func (a *application) accessName() string {
	if a.form.Proxy {
		return "本地代理"
	}
	return "系统分流"
}

func (a *application) connectedTopBar(c *ui.Context, p colors, metrics connectedMetrics, leadingInset float32) {
	ui.Row(c).Height(52).Shrink(0).Padding(0, max(metrics.inset, c.TitleBar().Right+8), 0, leadingInset).DragWindow().Children(func() {
		if !a.isSidebarShown() {
			ui.Text(c, "ZVPN · "+a.accessName()).FontSize(12).FontWeight(500).TextColor(p.muted)
		}
		ui.Spacer(c)
		ui.Text(c, a.status.Endpoint).Font("monospace").FontSize(12).FontWeight(500).TextColor(p.muted)
	})
}

func (a *application) connectedBanner(c *ui.Context, p colors, metrics connectedMetrics) {
	current := a.current()
	banner := ui.Row(c).Shrink(0).Padding(metrics.bannerPaddingY, metrics.bannerPaddingX).Gap(metrics.bannerGap).Radius(10)
	banner.Gradient(p.bannerTop, p.bannerBottom, 180).Shadow(0, 1, 3, 0, ui.RGBA(15, 35, 85, 0.22))
	banner.Children(func() {
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(6).Children(func() {
			ui.Row(c).Gap(10).Children(func() {
				ui.Text(c, current.Name).FontSize(metrics.bannerTextSize).LineHeight(1.25).FontWeight(700).TextColor(p.onBanner).Role(ui.RoleHeading).MinWidth(0).MaxLines(1).Tooltip(current.Name)
				ui.Row(c).Height(22).Shrink(0).PaddingX(9).Gap(5).Radius(11).Background(p.bannerChip).Children(func() {
					dot(c, 7, p.onBanner)
					ui.Text(c, stateNames[a.status.Stage]).FontSize(12).FontWeight(600).TextColor(p.onBanner)
				})
			})
			ui.Row(c).Gap(8).Children(func() {
				ui.Text(c, current.Gateway).Font("monospace").FontSize(12).TextColor(p.onBannerMuted).MinWidth(0).MaxLines(1).Tooltip(current.Gateway)
				if metrics.showsActivity {
					ui.Text(c, "·").FontSize(12).TextColor(p.onBannerMuted)
					ui.Text(c, activityText(a.session.perSecond)).FontSize(12).TextColor(p.onBannerMuted).Shrink(0).SingleLine()
				}
			})
		})
		ui.Column(c).Shrink(0).AlignItems(ui.End).Children(func() {
			ui.Text(c, "连接时长").FontSize(11).TextColor(p.onBannerMuted)
			ui.Text(c, elapsedText(a.status.Since)).FontSize(metrics.bannerTextSize + 1).LineHeight(1.2).FontWeight(700).TextColor(p.onBanner).FontFeatures("tnum")
		})
		disconnect := ui.ButtonBase(c.Key("disconnect")).Label("断开连接").Shrink(0).Height(34).PaddingX(15).Radius(7).Background(p.bannerButton).Border(1, p.bannerButtonBorder).FocusRingColor(p.onBanner).OnClick(a.stop)
		if disconnect.Pressed() {
			disconnect.Background(p.bannerButtonPressed)
		} else if disconnect.Hovered() {
			disconnect.Background(p.bannerButtonHover)
		}
		disconnect.Children(func() { ui.Text(c, "断开连接").FontWeight(600).TextColor(p.onBanner) })
	})
}

func (a *application) connectedLayoutSwitch(c *ui.Context, p colors) {
	ui.Row(c).Shrink(0).Padding(0, 0, 0, 4).Gap(8).Children(func() {
		ui.Text(c, "本次连接流量").FontSize(12).FontWeight(600).TextColor(p.muted).Role(ui.RoleHeading)
		ui.Spacer(c)
		chosen := int(a.prefs.ConnectedLayout)
		segments(c, p, "显示方式", &chosen, []string{"通路图", "清单"}, func() {
			a.prefs.ConnectedLayout = connectedLayout(chosen)
			a.session.showsAllRoutes = false
			a.save()
		}).Width(140).Height(28)
	})
}

func (a *application) copyButton(c *ui.Context, p colors, name, label, copied string) {
	session := a.session
	if session.copiedText == copied && c.Now().Sub(session.copiedAt) < 1500*time.Millisecond {
		label = "已复制"
	}
	button := ui.ButtonBase(c.Key(name)).Label(name).Height(22).PaddingX(6).Radius(5).Cursor(ui.CursorPointer).OnClick(func() {
		mygo.Clipboard.WriteText(copied)
		session.copiedText, session.copiedAt = copied, time.Now()
	})
	highlightOnHover(button, c.Theme().SurfaceHover)
	button.Children(func() { ui.Text(c, label).FontSize(12).TextColor(p.accent) })
}
