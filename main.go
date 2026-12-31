package main

import (
	"context"
	"errors"
	"log"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	updaterwindow "github.com/egoist/mygo/plugins/updater/native"
	"github.com/egoist/mygo/ui"

	"zvpn/internal/network"
	"zvpn/internal/profile"
	"zvpn/internal/tunnel"
)

const disconnectTimeout = 10 * time.Second

type application struct {
	win                *mygo.Window
	tray               *mygo.Tray
	draft              tunnel.Settings
	editor             *profile.Editor
	previous           *profile.Fields
	probe              *inspection
	notice             string
	dir, prefsPath     string
	prefs              preferences
	profiles           []profile.Profile
	index              int
	form               tunnel.Settings
	password, code     string
	remember, advanced bool
	message            string
	status             tunnel.Status
	session            *trafficSession
	focusesPassword    bool
	hidesSidebar       bool
	aboutWindow        *mygo.Window
	updates            updateSettings
	cancel             context.CancelFunc
	tunnelClosed       chan struct{}
	quitting           bool
	vault              tunnel.Vault
}

func main() {
	mygo.App.SetName("ZVPN")
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	mygo.Use(updaterwindow.New(updater.Options{Language: "zh-Hans"}))
	mygo.App.WhenReady(func() {
		dir, err := profile.DefaultDir()
		if err != nil {
			log.Fatal(err)
		}
		data, err := mygo.App.Path(mygo.PathUserData)
		if err != nil {
			log.Fatal(err)
		}
		a := &application{dir: dir, prefsPath: filepath.Join(data, "settings.json"), vault: mygo.Secrets.Service("app.zvpn.login")}
		a.prefs, err = loadPrefs(a.prefsPath)
		a.reload(a.prefs.Selected)
		if err != nil {
			a.message = "无法读取 ZVPN 偏好设置，请检查文件权限"
		}
		a.win = mygo.NewWindow(mygo.WindowOptions{Title: "ZVPN", Width: 820, Height: 580, MinWidth: 710, MinHeight: 520, TitleBarStyle: mygo.TitleBarHiddenInset, Content: ui.View(a.view)})
		if runtime.GOOS == "darwin" {
			a.installMenu()
		}
		a.installTray()
		a.syncUpdateSettings()
		updater.OnChange(a.syncUpdateSettings)
		mygo.App.OnDidBecomeActive(a.win.Invalidate)
		mygo.App.OnActivate(func(visible bool) {
			if !visible {
				a.show()
			}
		})
		mygo.App.OnSecondInstance(func([]string, string) { a.show() })
		// Closing the window keeps an active VPN available. Quit tears it down.
		a.win.OnClose(func(e *mygo.CloseEvent) {
			if !a.quitting {
				e.PreventDefault()
				a.password, a.code = "", ""
				a.win.Hide()
			}
		})
		mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
			a.quitting = true
			if a.probe != nil {
				a.probe.cancel()
			}
			a.disconnectBeforeQuit()
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func (a *application) busy() bool { return a.status.Stage != tunnel.Idle }

func (a *application) locked() bool { return a.busy() || a.editor != nil || a.probe != nil }

func (a *application) current() profile.Profile {
	if len(a.profiles) == 0 {
		return profile.Profile{}
	}
	return a.profiles[a.index]
}

func (a *application) reload(selected string) {
	if a.locked() {
		return
	}
	all, err := profile.Load(a.dir)
	for _, path := range a.prefs.Files {
		if !slices.ContainsFunc(all, func(p profile.Profile) bool { return p.Path == path }) {
			all = append(all, profile.Read(path))
		}
	}
	a.profiles = all
	i := slices.IndexFunc(all, func(p profile.Profile) bool { return p.Path == selected })
	if i < 0 {
		i = slices.IndexFunc(all, func(p profile.Profile) bool { return p.Last })
	}
	a.selectProfile(max(0, i))
	if err != nil && (len(all) == 0 || len(all) > len(a.prefs.Files)) {
		a.message = err.Error()
	}
}

func (a *application) selectProfile(index int) {
	if a.locked() {
		return
	}
	a.index = index
	a.notice = ""
	a.password, a.code, a.message = "", "", ""
	a.remember, a.advanced = false, false
	p := a.current()
	var found bool
	a.form, found = a.prefs.Settings[p.Path+"|"+p.Gateway]
	if !found {
		a.form = tunnel.Settings{Username: p.User, Port: "10808", Proxy: !network.HasHelper()}
	}
	a.remember = a.stored()
}

func (a *application) request() tunnel.Request {
	return tunnel.Request{Settings: a.form, Gateway: a.current().Gateway, Remember: a.remember}
}

func (a *application) stored() bool { return a.prefs.Saved[a.request().Key()] }

func (a *application) save() {
	if err := a.prefs.save(a.prefsPath); err != nil {
		a.message = "无法保存 ZVPN 偏好设置，请检查目录权限"
	}
}

func (a *application) saveForm() {
	p := a.current()
	a.prefs.Selected = p.Path
	a.prefs.Settings[p.Path+"|"+p.Gateway] = a.form
	a.save()
}

func (a *application) add() {
	if a.locked() {
		return
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: "打开 UniVPN 配置", ShowHiddenFiles: true, Multiple: true, Filters: []mygo.FileFilter{{Name: "UniVPN 配置", Extensions: []string{"ini"}}}})
	if err != nil {
		a.message = "无法打开文件选择器"
		return
	}
	if len(paths) == 0 {
		return
	}
	for _, path := range paths {
		if filepath.Dir(path) != a.dir && !slices.Contains(a.prefs.Files, path) {
			a.prefs.Files = append(a.prefs.Files, path)
		}
	}
	a.reload(paths[0])
	a.prefs.Selected = a.current().Path
	a.save()
}

func (a *application) remove() {
	if a.locked() {
		return
	}
	path := a.current().Path
	if !slices.Contains(a.prefs.Files, path) {
		return
	}
	a.prefs.Files = slices.DeleteFunc(a.prefs.Files, func(s string) bool { return s == path })
	a.reload("")
	a.prefs.Selected = a.current().Path
	a.save()
}

func (a *application) forget() {
	if a.locked() {
		return
	}
	key := a.request().Key()
	if err := a.vault.Delete(key); err != nil && !errors.Is(err, mygo.ErrSecretNotFound) {
		a.message = "未能从" + credentialStoreName + "删除密码"
		return
	}
	delete(a.prefs.Saved, key)
	a.remember = false
	a.message = ""
	a.save()
}

func (a *application) connect() {
	if a.locked() || a.advanced || a.current().Problem != "" || len(a.profiles) == 0 {
		return
	}
	a.form.Username = strings.TrimSpace(a.form.Username)
	r := a.request()
	r.Password = []byte(a.password)
	r.UseStored = a.remember && a.stored() && len(r.Password) == 0
	a.notice = ""
	if err := r.Validate(); err != nil {
		a.message = err.Error()
		a.focusesPassword = r.Username != "" && len(r.Password) == 0 && !r.UseStored
		clear(r.Password)
		return
	}
	if !r.Proxy && !network.HasHelper() {
		a.message = "系统分流需要安装版 ZVPN，请改用本地代理"
		clear(r.Password)
		return
	}
	a.message, a.password, a.code = "", "", ""
	a.saveForm()
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	closed := make(chan struct{})
	a.tunnelClosed = closed
	session := &trafficSession{}
	a.session = session
	a.status = tunnel.Status{Stage: tunnel.Authenticating}
	a.syncTray()
	go func() {
		err := tunnel.Run(ctx, r, a.vault, &session.stats, func(st tunnel.Status) {
			a.win.Update(func() {
				if st.Saved && !a.prefs.Saved[r.Key()] {
					a.prefs.Saved[r.Key()] = true
					a.save()
				}
				if a.status.Stage != tunnel.Stopping {
					a.status = st
					a.syncTray()
				}
			})
			if st.Stage == tunnel.Connected {
				go a.sampleTraffic(ctx, session)
			}
		})
		cancel()
		close(closed)
		a.win.Update(func() {
			if err != nil && a.status.Stage != tunnel.Stopping {
				a.message = err.Error()
			}
			a.status = tunnel.Status{}
			a.syncTray()
			a.cancel = nil
			a.session = nil
			a.code = ""
		})
	}()
}

func (a *application) sampleTraffic(ctx context.Context, session *trafficSession) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			reading := trafficReading{down: session.stats.Down.Load(), up: session.stats.Up.Load()}
			a.win.Update(func() { session.record(reading) })
		}
	}
}

func (a *application) stop() {
	if a.cancel != nil {
		a.status.Stage = tunnel.Stopping
		a.syncTray()
		a.cancel()
	}
}

func (a *application) disconnectBeforeQuit() {
	if a.cancel == nil {
		return
	}
	a.stop()
	select {
	case <-a.tunnelClosed:
	case <-time.After(disconnectTimeout):
		log.Print("断开连接超时，继续退出")
	}
}

func (a *application) submitCode() {
	code := strings.TrimSpace(a.code)
	if code == "" || len(code) > 31 {
		a.message = "请输入有效的验证码"
		return
	}
	select {
	case a.status.OTP <- []byte(code):
		a.status = tunnel.Status{Stage: tunnel.Authenticating}
		a.syncTray()
		a.code, a.message = "", ""
	default:
		a.message = "验证码请求已过期，请重新连接"
	}
}

func (a *application) editOptions() {
	if a.locked() {
		return
	}
	a.notice = ""
	a.draft = a.form
	a.advanced = true
	a.message = ""
}

func (a *application) discardOptions() {
	a.advanced = false
	a.message = ""
}

func (a *application) applyOptions() {
	form := a.draft
	form.Pin = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(form.Pin), ":", ""))
	form.Domain = strings.TrimSpace(form.Domain)
	form.ServerName = strings.TrimSpace(form.ServerName)
	form.DNS = strings.TrimSpace(form.DNS)
	form.Port = strings.TrimSpace(form.Port)
	if err := (tunnel.Request{Gateway: a.current().Gateway, Settings: form}).ValidateSettings(); err != nil {
		a.message = err.Error()
		return
	}
	if form.Compatibility != a.form.Compatibility || form.Pin != a.form.Pin || form.ServerName != a.form.ServerName || form.Domain != a.form.Domain {
		a.password = ""
		a.remember = false
	}
	a.form = form
	if a.stored() {
		a.remember = true
	}
	a.discardOptions()
	a.saveForm()
}
