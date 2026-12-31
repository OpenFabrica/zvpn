package main

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

const gaugeLabelWidth = 60

var gaugeTicks = []struct {
	label    string
	position float32
}{{"0", 0}, {"10 KB/s", rateLevel(10 << 10)}, {"1 MB/s", rateLevel(1 << 20)}, {"100 MB/s", 1}}

func (a *application) connectionList(c *ui.Context, p colors, paddingX float32) {
	session := a.session
	ui.Scroll(c.Key("connection-list")).Grow(1).MinHeight(0).Gap(14).Children(func() {
		card(c, p, func() {
			ui.Row(c).AlignItems(ui.Stretch).Children(func() {
				trafficGauge(c, p, paddingX, "本次下载", p.download, session.total.down, session.perSecond.down)
				ui.Box(c).Width(1).Shrink(0).Background(c.Theme().Border)
				trafficGauge(c, p, paddingX, "本次上传", p.upload, session.total.up, session.perSecond.up)
			})
		}).Padding(0).Shrink(0)
		ui.Column(c).Shrink(0).Gap(6).Children(func() {
			ui.Text(c, "网络与路由").FontSize(12).FontWeight(600).TextColor(p.muted).Role(ui.RoleHeading).Margin(0, 0, 0, 4)
			card(c, p, func() { a.connectionRows(c, p, paddingX) }).Padding(0).Gap(0)
		})
	})
}

func trafficGauge(c *ui.Context, p colors, paddingX float32, label string, color ui.Color, total, perSecond uint64) {
	ui.Column(c).Grow(1).Basis(0).MinWidth(0).Padding(15, paddingX, 14, paddingX).Gap(10).Children(func() {
		ui.Row(c).Gap(6).Children(func() {
			ui.Box(c).Size(8, 8).Radius(2).Background(color)
			ui.Text(c, label).FontSize(12).FontWeight(600).TextColor(p.muted).SingleLine()
			ui.Spacer(c)
			if perSecond == 0 {
				ui.Text(c, rateText(perSecond)).FontSize(12).FontWeight(500).TextColor(p.muted).SingleLine()
			} else {
				ui.Text(c, "当前 "+rateText(perSecond)).FontSize(12).FontWeight(600).FontFeatures("tnum").SingleLine()
			}
		})
		ui.Text(c, amountText(total)).FontSize(24).LineHeight(1.15).FontWeight(700).FontFeatures("tnum").SingleLine()
		ui.Box(c).FillWidth().Height(24).AccessHidden(true).Draw(func(painter *ui.Painter, r ui.Rect) {
			track := ui.Rect{X: r.X, Y: r.Y, W: r.W, H: 8}
			painter.Fill(track, p.track, 4)
			painter.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * rateLevel(perSecond), H: 8}, color, 4)
			for _, tick := range gaugeTicks[1 : len(gaugeTicks)-1] {
				painter.Fill(ui.Rect{X: r.X + r.W*tick.position, Y: r.Y, W: 1, H: 8}, p.outline, 0)
			}
		}).Children(func() {
			for i, tick := range gaugeTicks {
				mark := ui.Box(c).Absolute().Top(12).Width(gaugeLabelWidth)
				switch i {
				case 0:
					mark.Left(0).AlignItems(ui.Start)
				case len(gaugeTicks) - 1:
					mark.Right(0).AlignItems(ui.End)
				default:
					mark.LeftPercent(tick.position*100).Margin(0, 0, 0, -gaugeLabelWidth/2).AlignItems(ui.Center)
				}
				mark.Children(func() { ui.Text(c, tick.label).FontSize(10).TextColor(p.muted).SingleLine() })
			}
		})
	})
}

func (a *application) connectionRows(c *ui.Context, p colors, paddingX float32) {
	st, session := a.status, a.session
	row := func(label string, value, trailing func()) {
		ui.Row(c).MinHeight(41).PaddingX(paddingX).Gap(12).Children(func() {
			ui.Text(c, label).Width(84).Shrink(0).FontSize(12).TextColor(p.muted)
			value()
			ui.Spacer(c)
			trailing()
		})
	}
	address := func(text string) func() {
		return func() { ui.Text(c, text).Font("monospace").FontWeight(500).SingleLine().Selectable() }
	}
	row("虚拟 IP", address(st.Address), func() { a.copyButton(c, p, "复制虚拟 IP", "复制", st.Address) })
	divider(c)
	if a.form.Proxy {
		row("代理地址", address(st.Endpoint), func() { a.copyButton(c, p, "复制代理地址", "复制", st.Endpoint) })
	} else {
		row("网络接口", address(st.Endpoint), func() { ui.Text(c, a.accessName()).FontSize(12).TextColor(p.muted) })
	}
	divider(c)
	summary := fmt.Sprintf("%d 条", len(st.Routes))
	if st.Skipped > 0 {
		summary += fmt.Sprintf("，跳过 %d 条", st.Skipped)
	}
	row("分流网段", func() { ui.Text(c, summary).FontWeight(500).SingleLine() }, func() {
		if len(st.Routes) == 0 {
			return
		}
		label, icon := "展开列表", "chevron.down"
		if session.showsAllRoutes {
			label, icon = "收起列表", "chevron.up"
		}
		ui.ButtonBase(c.Key("toggle-routes")).Label(label).Expanded(session.showsAllRoutes).Height(22).PaddingX(6).Gap(5).Radius(5).Cursor(ui.CursorPointer).OnClick(func() {
			session.showsAllRoutes = !session.showsAllRoutes
		}).Children(func() {
			ui.Text(c, label).FontSize(12).TextColor(p.accent)
			symbol(c, icon, 10, p.accent)
		})
	})
	if !session.showsAllRoutes {
		return
	}
	divider(c)
	ui.Column(c).Padding(12, paddingX, 14, paddingX).Gap(10).Children(func() {
		ui.Row(c).Wrap().Gap(8).Children(func() {
			for _, route := range st.Routes {
				ui.Box(c).Padding(4, 8).Radius(5).Background(p.track).Children(func() {
					ui.Text(c, route.String()).Font("monospace").FontSize(12).SingleLine().Selectable()
				})
			}
		})
		if st.Skipped > 0 {
			hint(c, skippedRoutesReason)
		}
	})
}
