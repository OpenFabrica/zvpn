// Package tunnel owns one login and its packet pumps. All resources have a
// single lifetime, including while the user is approving an interface.
package tunnel

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"zvpn/internal/network"
	"zvpn/third_party/univpn/netstack"
	"zvpn/third_party/univpn/proxy"
	"zvpn/third_party/univpn/vpn"
)

type Settings struct {
	Username      string
	Domain        string
	ServerName    string
	Pin           string
	Compatibility bool
	Destinations  string
	Proxy         bool
	Port          string
	DNS           string
}

type Request struct {
	Settings
	Gateway   string
	Password  []byte
	Remember  bool
	UseStored bool
}

type Vault interface {
	Get(string) ([]byte, error)
	Set(string, []byte) error
	Delete(string) error
}

func (r Request) Key() string {
	// Changing a TLS or login identity must never silently reuse a password.
	parts := []string{r.Gateway, r.Username, r.Domain, r.ServerName, r.Pin}
	if r.Compatibility {
		parts = append(parts, "compat-tls12")
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(parts, "\x00"))))
}

type Stage int

const (
	Idle Stage = iota
	Authenticating
	Challenge
	Configuring
	Connected
	Stopping
)

type Status struct {
	Stage             Stage
	OTP               chan<- []byte
	Address, Endpoint string
	Routes            []netip.Prefix
	Skipped           int
	Since             time.Time
	Warning           string
	Saved             bool
}

type Stats struct{ Up, Down atomic.Uint64 }

func (r Request) tlsOptions() vpn.TLSOptions {
	return vpn.TLSOptions{Gateway: r.Gateway, ServerName: r.ServerName, PinSHA256: r.Pin, Compatibility: r.Compatibility}
}

func (r Request) Validate() error {
	if strings.TrimSpace(r.Username) == "" || len(r.Username) > 256 {
		return errors.New("请输入有效的用户名")
	}
	if len(r.Password) == 0 && !r.UseStored {
		return errors.New("请输入 VPN 密码")
	}
	if len(r.Password) > 128 {
		return errors.New("密码长度超过 128 字节")
	}
	return r.ValidateSettings()
}

func (r Request) ValidateSettings() error {
	if len(r.Domain) > 255 || strings.ContainsRune(r.Domain+r.ServerName+r.Username, 0) {
		return errors.New("认证域或登录信息无效")
	}
	if r.Compatibility && r.Pin == "" {
		return errors.New("旧版网关兼容模式需要核对证书指纹，请使用「检测网关」")
	}
	if _, err := r.tlsOptions().Config(); err != nil {
		return errors.New("请检查网关与证书指纹，SHA-256 指纹应为 64 位十六进制")
	}
	if _, err := network.ParseRoutes(r.Destinations); err != nil {
		return err
	}
	if r.Proxy {
		n, err := strconv.ParseUint(r.Port, 10, 16)
		if err != nil || n == 0 {
			return errors.New("本地代理端口应为 1 到 65535")
		}
		if r.DNS != "" {
			ip, err := netip.ParseAddr(r.DNS)
			if err != nil || !ip.Is4() || !ip.IsPrivate() {
				return errors.New("请填写内网 DNS 的 IPv4 地址")
			}
		}
	}
	return nil
}

func loginError(err error) error {
	var legacy *vpn.LegacyError
	var cert *tls.CertificateVerificationError
	var netErr net.Error
	switch {
	case errors.As(err, &legacy):
		return legacy
	case errors.Is(err, vpn.ErrSessionRevoked):
		return errors.New("网关已终止当前会话，请检查是否在其他设备登录")
	case strings.HasPrefix(err.Error(), "VPN discovery:"):
		return errors.New("网关 TLS 已建立，但 UniVPN 网关探测未通过，未发送登录信息。")
	case strings.HasPrefix(err.Error(), "VPN authentication response:"):
		return errors.New("网关探测通过，但未收到支持的登录响应。请核对认证方式和网关版本。")
	case strings.HasPrefix(err.Error(), "VPN virtual address response:"):
		return errors.New("登录成功，但未收到支持的虚拟地址响应。")
	case handshakeRejected(err):
		return errors.New("网关拒绝了 TLS 握手。请点击「检测网关」检查兼容模式和证书。")
	case strings.Contains(err.Error(), "pin mismatch"):
		return errors.New("网关证书指纹与已保存的值不一致，请联系管理员核实。")
	case strings.Contains(err.Error(), "expired or not yet valid"):
		return errors.New("网关证书已过期或尚未生效，请检查日期并联系管理员。")
	case errors.As(err, &cert), strings.Contains(err.Error(), "certificate"):
		return errors.New("无法验证网关证书。请点击「检测网关」，并与管理员核对证书信息。")
	case errors.Is(err, vpn.ErrEndpointComplianceRequired):
		return errors.New("网关要求终端合规检查，请使用官方客户端")
	case strings.Contains(err.Error(), "password change"):
		return errors.New("网关要求先修改密码，请在官方客户端完成")
	case strings.Contains(err.Error(), "authentication rejected"):
		return errors.New("认证被拒绝，请检查用户名、密码或验证码")
	case errors.Is(err, context.DeadlineExceeded):
		return errors.New("验证超时，请重新连接")
	case errors.As(err, &netErr) && netErr.Timeout():
		return errors.New("等待网关响应超时，请检查网络和端口")
	case errors.As(err, &netErr):
		var dial *net.OpError
		if errors.As(err, &dial) && dial.Op == "dial" {
			return errors.New("无法建立 TCP 连接，请检查网络、地址和端口")
		}
		return errors.New("网关中断了连接，请核对 TLS 设置和认证方式")
	default:
		return errors.New("登录或隧道协商失败，请确认网关支持 UniVPN v1 TLS 和密码认证")
	}
}

// Run takes ownership of Password. Notify is called serially, outside of
// packet processing. Cancellation closes both TLS channels before returning.
func Run(ctx context.Context, r Request, vault Vault, stats *Stats, notify func(Status)) error {
	defer clear(r.Password)
	if err := r.Validate(); err != nil {
		return err
	}
	if len(r.Password) == 0 {
		password, err := vault.Get(r.Key())
		if err != nil || len(password) == 0 {
			return errors.New("无法读取已保存的密码，请重新输入密码")
		}
		r.Password = password
		defer clear(password)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	s, err := vpn.Login(ctx, vpn.Options{TLS: r.tlsOptions(), Domain: r.Domain, Username: r.Username, Password: r.Password,
		OTP: func(ctx context.Context) ([]byte, error) {
			codes := make(chan []byte, 1)
			notify(Status{Stage: Challenge, OTP: codes})
			select {
			case code := <-codes:
				notify(Status{Stage: Authenticating})
				return code, nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		},
	})
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return loginError(err)
	}
	defer s.Close()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	st := Status{Stage: Configuring, Address: s.VIP.String()}
	notify(st)
	if r.Remember && !r.UseStored {
		if vault.Set(r.Key(), r.Password) != nil {
			st.Warning = "密码未能保存到系统"
		} else {
			st.Saved = true
		}
		notify(st)
	}
	clear(r.Password)
	requested, _ := network.ParseRoutes(r.Destinations)
	var local []netip.Prefix
	if !r.Proxy {
		local, err = network.LocalNetworks()
		if err != nil {
			return errors.New("无法读取本机网段，已停止配置")
		}
	}
	plan, err := network.Choose(s.VIP, s.Routes, requested, local, s.Peers)
	if err != nil {
		return err
	}
	st.Routes, st.Skipped = plan.Routes, plan.Skipped
	return serve(ctx, s, r.Settings, plan, stats, func(endpoint string) {
		st.Stage, st.Endpoint, st.Since = Connected, endpoint, time.Now()
		notify(st)
	})
}

type packets interface {
	Inject([]byte) error
	Receive(context.Context) ([]byte, error)
	Close()
}

func serve(parent context.Context, s *vpn.Session, settings Settings, plan network.Plan, stats *Stats, ready func(string)) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	var device packets
	started := make(chan struct{})
	// Keep both TLS channels alive during the system approval dialog.
	done := make(chan error, 1)
	go func() {
		err := s.Run(ctx, func(p []byte) error {
			select {
			case <-started:
				if err := device.Inject(p); err != nil {
					return err
				}
				stats.Down.Add(uint64(len(p)))
			default: // The local device is not up yet.
			}
			return nil
		}, func(ctx context.Context) ([]byte, error) {
			select {
			case <-started:
				p, err := device.Receive(ctx)
				if err == nil {
					stats.Up.Add(uint64(len(p)))
				}
				return p, err
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		})
		done <- err
		cancel()
	}()
	var serverDone <-chan error
	var setupErr error
	var endpoint string
	if settings.Proxy {
		device, endpoint, serverDone, setupErr = startProxy(ctx, cancel, settings, plan)
	} else {
		var d *network.Device
		d, setupErr = network.Open(ctx, plan)
		if setupErr == nil {
			device = d
			endpoint = d.Name
		}
	}
	if setupErr == nil && ctx.Err() == nil {
		close(started)
		ready(endpoint)
	} else {
		cancel()
	}
	err := <-done
	cancel()
	if serverDone != nil {
		if e := <-serverDone; e != nil && !errors.Is(e, context.Canceled) {
			setupErr = errors.New("本地代理已停止")
		}
	}
	if device != nil {
		device.Close()
	}
	switch {
	case parent.Err() != nil:
		return parent.Err()
	case errors.Is(err, vpn.ErrSessionRevoked):
		return errors.New("网关已终止会话")
	case errors.Is(err, vpn.ErrReauthenticationRequired):
		return errors.New("网关要求重新认证")
	case setupErr != nil && !errors.Is(setupErr, context.Canceled):
		return setupErr
	default:
		return errors.New("VPN 通道已关闭，请检查网络后重新连接")
	}
}

func startProxy(ctx context.Context, cancel context.CancelFunc, settings Settings, plan network.Plan) (packets, string, <-chan error, error) {
	policy := &netstack.Policy{Allow: plan.Routes}
	if settings.DNS != "" {
		ip, err := netip.ParseAddr(settings.DNS)
		if err != nil || !policy.Allowed(ip) {
			return nil, "", nil, errors.New("DNS 不在允许的内网范围内")
		}
		policy.DNS = []netip.Addr{ip}
	}
	listener, err := proxy.Listen("127.0.0.1:" + settings.Port)
	if err != nil {
		return nil, "", nil, errors.New("本地代理端口不可用，请更换端口")
	}
	n, err := netstack.New(plan.VIP, 1400)
	if err != nil {
		listener.Close()
		return nil, "", nil, errors.New("创建本地网络失败")
	}
	policy.Net = n
	server := proxy.Server{Dial: policy.DialContext}
	done := make(chan error, 1)
	go func() { done <- server.Serve(ctx, listener); cancel() }()
	return n, listener.Addr().String(), done, nil
}
