package main

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/plugins/sfsymbols"
	"github.com/egoist/mygo/ui"
)

const (
	visibleRoutes  = 7
	routeRowHeight = 34
	nodeBadgeSize  = 68
	laneHeight     = 20
	flowSpacing    = 16
	flowSpeed      = 36
	flowFrameRate  = 20
)

const skippedRoutesReason = "跳过的路由与本地网络冲突，或超出私有范围"

type mapMetrics struct{ padding, nodeWidth, fanWidth, amountSize float32 }

func mapMetricsFor(width float32) mapMetrics {
	switch {
	case width < 560:
		return mapMetrics{padding: 12, nodeWidth: 80, fanWidth: 30, amountSize: 21}
	case width < 760:
		return mapMetrics{padding: 20, nodeWidth: 112, fanWidth: 40, amountSize: 27}
	default:
		return mapMetrics{padding: 20, nodeWidth: 112, fanWidth: 58, amountSize: 27}
	}
}

func (a *application) routeMap(c *ui.Context, p colors, width float32) {
	metrics := mapMetricsFor(width)
	card(c, p, func() {
		ui.Row(c).Grow(1).Children(func() {
			a.localNode(c, p, metrics)
			a.tunnelLanes(c, p, metrics)
			mapNode(c, p, metrics, "checkmark.shield.fill", true, func() {
				ui.Text(c, "VPN 网关").FontSize(14).FontWeight(650)
				ui.Text(c, "TLS 隧道").FontSize(12).TextColor(p.muted)
			})
			a.routeBranches(c, p, metrics)
		})
	}).Grow(1).Padding(0, metrics.padding)
}

func mapNode(c *ui.Context, p colors, metrics mapMetrics, icon string, isGateway bool, details func()) {
	ui.Box(c).Size(metrics.nodeWidth, nodeBadgeSize).Shrink(0).Children(func() {
		badge := ui.Box(c).Absolute().Left((metrics.nodeWidth-nodeBadgeSize)/2).Top(0).Size(nodeBadgeSize, nodeBadgeSize).Radius(18).Center()
		color := c.Theme().Text
		if isGateway {
			badge.Background(c.Theme().Accent)
			color = p.onBanner
		} else {
			badge.Border(1.5, p.outline)
		}
		badge.Children(func() {
			sfsymbols.Symbol(c, icon).Size(28).Weight(sfsymbols.Regular).Color(color).Fallback(symbolFallbacks[icon])
		})
		ui.Column(c).Absolute().Left(-20).Right(-20).Top(nodeBadgeSize + 9).AlignItems(ui.Center).Gap(2).Children(details)
	})
}

func (a *application) localNode(c *ui.Context, p colors, metrics mapMetrics) {
	st := a.status
	mapNode(c, p, metrics, "laptopcomputer", false, func() {
		ui.Text(c, deviceName).FontSize(14).FontWeight(650)
		ui.Text(c, st.Address).FontSize(12).FontFeatures("tnum").SingleLine().Selectable()
		if !a.form.Proxy {
			ui.Text(c, st.Endpoint).FontSize(12).TextColor(p.muted)
			return
		}
		ui.Text(c, "HTTP / SOCKS5").FontSize(12).TextColor(p.muted).SingleLine()
		ui.Text(c, st.Endpoint).FontSize(12).FontFeatures("tnum").SingleLine().Selectable()
		a.copyButton(c, p, "复制代理地址", "复制代理地址", st.Endpoint)
	})
}

func (a *application) tunnelLanes(c *ui.Context, p colors, metrics mapMetrics) {
	session := a.session
	summary := func(label string, total, perSecond uint64) {
		ui.Column(c).AlignItems(ui.Center).Children(func() {
			ui.Text(c, label).FontSize(12).TextColor(p.muted)
			ui.Text(c, amountText(total)).FontSize(metrics.amountSize).LineHeight(1.25).FontWeight(650).FontFeatures("tnum").SingleLine()
			ui.Text(c, rateText(perSecond)).FontSize(12).TextColor(p.muted).FontFeatures("tnum").SingleLine()
		})
	}
	ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(8).Children(func() {
		summary("本次下载", session.total.down, session.perSecond.down)
		tunnelLane(c, p, p.download, session.perSecond.down, -1)
		tunnelLane(c, p, p.upload, session.perSecond.up, 1)
		summary("本次上传", session.total.up, session.perSecond.up)
	})
}

func tunnelLane(c *ui.Context, p colors, color ui.Color, perSecond uint64, direction float64) {
	ui.Box(c).FillWidth().Height(laneHeight).AccessHidden(true).Draw(func(painter *ui.Painter, r ui.Rect) {
		center := r.Y + r.H/2
		if perSecond == 0 {
			painter.Fill(ui.Rect{X: r.X, Y: center - 2, W: r.W, H: 4}, p.idle, 0)
			return
		}
		thickness := 6 + rateLevel(perSecond)*9
		lane := ui.Rect{X: r.X, Y: center - thickness/2, W: r.W, H: thickness}
		painter.Fill(lane, color, 0)
		offset := 0.0
		if !painter.Preferences().ReduceMotion {
			offset = math.Mod(float64(painter.Now().UnixMilli())/1000*flowSpeed, flowSpacing) * direction
			painter.AnimationFrameRate(flowFrameRate)
		}
		painter.Clip(lane, 0, func() {
			for x := float32(offset) - flowSpacing; x < r.W+flowSpacing; x += flowSpacing {
				painter.Fill(ui.Rect{X: r.X + x, Y: center - 1.5, W: 6, H: 3}, p.onBanner, 1.5)
			}
		})
	})
}

type routeBranch int

const (
	routedBranch routeBranch = iota
	overflowBranch
	skippedBranch
)

func (a *application) routeBranches(c *ui.Context, p colors, metrics mapMetrics) {
	routes, skipped := a.status.Routes, a.status.Skipped
	hidden := 0
	if len(routes) > visibleRoutes {
		hidden = len(routes) - visibleRoutes + 1
	}
	shown := routes[:len(routes)-hidden]
	branches := make([]routeBranch, len(shown), visibleRoutes+1)
	if hidden > 0 {
		branches = append(branches, overflowBranch)
	}
	if skipped > 0 {
		branches = append(branches, skippedBranch)
	}
	height := float32(len(branches) * routeRowHeight)
	ui.Box(c).Size(metrics.fanWidth, height).Shrink(0).AccessHidden(true).Draw(func(painter *ui.Painter, r ui.Rect) {
		middle := r.Y + r.H/2
		for i, branch := range branches {
			end := r.Y + (float32(i)+0.5)*routeRowHeight
			curve := (&ui.Path{}).MoveTo(r.X, middle).CubeTo(r.X+r.W*0.52, middle, r.X+r.W*0.41, end, r.X+r.W, end)
			color := p.download
			if branch == skippedBranch {
				curve.Dash(0, 3, 4)
				color = p.outline
			}
			painter.StrokePath(curve, 1.5, color)
		}
	})
	ui.Column(c).Width(146).Shrink(0).Children(func() {
		for i, branch := range branches {
			ui.Row(c).Height(routeRowHeight).Padding(0, 0, 0, 9).Children(func() {
				switch branch {
				case routedBranch:
					ui.Text(c, shown[i].String()).FontFeatures("tnum").SingleLine().Selectable()
				case overflowBranch:
					a.allRoutes(c, p, fmt.Sprintf("另有 %d 条", hidden))
				case skippedBranch:
					ui.Textf(c, "跳过 %d 条", skipped).TextColor(p.muted).Tooltip(skippedRoutesReason)
				}
			})
		}
	})
}

func (a *application) allRoutes(c *ui.Context, p colors, label string) {
	session := a.session
	more := action(c, "", label, p.accent, false, func() { session.showsAllRoutes = !session.showsAllRoutes }).Margin(0, 0, 0, -8).Expanded(session.showsAllRoutes)
	ui.Popover(c, more, &session.showsAllRoutes, func() {
		ui.Column(c).Padding(8, 6, 6, 10).Gap(8).Children(func() {
			ui.Textf(c, "分流网段 %d 条", len(a.status.Routes)).FontWeight(600)
			ui.Scroll(c.Key("all-routes")).Width(180).Height(190).Children(func() {
				for _, route := range a.status.Routes {
					ui.Text(c, route.String()).LineHeight(2).FontFeatures("tnum").Selectable()
				}
			})
		})
	})
}
