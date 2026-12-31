package main

import (
	"context"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"zvpn/internal/tunnel"
)

type inspection struct {
	cancel   context.CancelFunc
	result   *tunnel.Report
	approved bool
}

func (a *application) inspectGateway() {
	if a.locked() || a.advanced || a.current().Gateway == "" {
		return
	}
	a.message, a.notice = "", ""
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	probe := &inspection{cancel: cancel}
	a.probe = probe
	gateway, settings := a.current().Gateway, a.form
	go func() {
		defer cancel()
		report, err := tunnel.Inspect(ctx, gateway, settings)
		a.win.Update(func() {
			if a.probe != probe {
				return
			}
			if err != nil {
				a.probe = nil
				a.message = err.Error()
				return
			}
			probe.result = &report
		})
	}()
}

func (a *application) closeInspection() {
	if a.probe != nil {
		a.probe.cancel()
		a.probe = nil
	}
	a.message = ""
}

func (a *application) trustGateway() {
	probe := a.probe
	if probe == nil || !probe.approved || probe.result == nil || !probe.result.ValidNow() || len(probe.result.Pin) != 64 {
		return
	}
	previous := a.form
	a.form.Pin = probe.result.Pin
	a.form.Compatibility = probe.result.Compatibility
	path := a.current().Path
	key := path + "|" + a.current().Gateway
	old, found := a.prefs.Settings[key]
	a.prefs.Settings[key] = a.form
	if err := a.prefs.save(a.prefsPath); err != nil {
		if found {
			a.prefs.Settings[key] = old
		} else {
			delete(a.prefs.Settings, key)
		}
		a.form = previous
		a.message = "保存信任设置失败，请检查目录权限"
		return
	}
	a.password = ""
	a.remember = false
	a.closeInspection()
	a.notice = "已保存证书指纹，请重新输入密码连接。"
}

func (a *application) inspectionView(c *ui.Context, p colors) {
	probe := a.probe
	if probe.result == nil {
		page(c, "inspect-gateway", func() {
			card(c, p, func() {
				step(c, p, stepRunning, "正在检测证书和 UniVPN 网关…", func() {
					hint(c, "检测不会提交用户名或密码。")
					ui.Row(c).Children(func() { ui.Button(c, "取消检测").Height(34).OnClick(a.closeInspection) })
				})
			})
		})
		return
	}
	r := probe.result
	isAccepted := r.Trusted && r.Compatibility == a.form.Compatibility
	page(c, "inspect-gateway", func() {
		card(c, p, func() {
			verdict, color := inspectionVerdict(r), c.Theme().Danger
			if r.ValidNow() && r.Trusted && r.Discovered {
				color = p.accent
			}
			ui.Text(c, verdict).FontSize(18).FontWeight(650).TextColor(color).Role(ui.RoleHeading)
			formRow(c, "证书名称", func() { certificateValue(c, r.Name).MaxLines(1).Tooltip(r.Name) })
			formRow(c, "有效期至", func() { certificateValue(c, r.NotAfter.Local().Format("2006-01-02 15:04")) })
			formRow(c, "SHA-256", func() {
				pin := strings.ToUpper(r.Pin)
				certificateValue(c, pin[:32]+"\n"+pin[32:]).LineHeight(1.45).Selectable()
				ui.Row(c).Margin(0, 0, 0, -8).Children(func() {
					action(c, "doc.on.doc", "复制指纹", p.accent, false, func() { mygo.Clipboard.WriteText(r.Pin) })
				})
			})
			if r.Compatibility {
				hint(c, "此网关需要 TLS 1.2 兼容模式，不支持前向保密。")
			}
			if r.ValidNow() && !isAccepted {
				hint(c, "请与单位管理员核对完整指纹。仅凭本次检测，无法确认网关身份。")
				ui.Checkbox(c, &probe.approved, "我已通过独立渠道核对完整指纹")
			}
		})
	})
	a.footer(c, p, inspectionNote(r, isAccepted), func() {
		if r.ValidNow() && !isAccepted {
			ui.PrimaryButton(c, "信任并保存到 ZVPN").Height(34).PaddingX(18).FontWeight(600).Disabled(!probe.approved).OnClick(a.trustGateway)
			return
		}
		ui.PrimaryButton(c, "返回登录").Height(34).PaddingX(18).FontWeight(600).OnClick(a.closeInspection)
	})
}

func certificateValue(c *ui.Context, value string) ui.Element {
	return ui.Text(c, value).Padding(7, 0, 0, 0)
}

func inspectionVerdict(r *tunnel.Report) string {
	switch {
	case !r.ValidNow():
		return "证书已过期或尚未生效"
	case !r.Trusted:
		return "证书尚未受信任"
	case r.Discovered:
		return "证书校验和网关探测通过"
	default:
		return "证书有效，网关探测未通过"
	}
}

func inspectionNote(r *tunnel.Report, isAccepted bool) string {
	switch {
	case !r.ValidNow():
		return "请联系管理员更新证书或核对系统时间。"
	case !isAccepted:
		return "确认后需重新输入密码"
	case !r.Discovered:
		return "未收到支持的 UniVPN 探测响应，未发送登录信息。"
	case r.Separate:
		return "网关使用旧版 HTTPS 登录。尚未提交账号密码或建立隧道。"
	default:
		return "尚未提交账号密码或建立隧道。"
	}
}
