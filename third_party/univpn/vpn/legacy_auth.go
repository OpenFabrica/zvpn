package vpn

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"zvpn/third_party/univpn/wire"
)

// LegacyError contains only an operation and a local diagnostic. The legacy
// request target carries credentials. Never include URLs or server text.
type LegacyError struct{ Stage, Reason string }

func (e *LegacyError) Error() string { return e.Stage + "：" + e.Reason }

func legacyFailure(stage, reason string) error { return &LegacyError{stage, reason} }

func gatewayMAC(addr net.Addr) (string, error) {
	tcp, ok := addr.(*net.TCPAddr)
	if !ok || tcp.IP.IsLoopback() {
		return "0000-0000-0000", nil
	}
	// Prefer the actual egress MAC. A utun has none, so use the active
	// physical IPv4 adapter in that case.
	interfaces, err := net.Interfaces()
	if err != nil {
		return "", err
	}
	var physical net.HardwareAddr
	for _, nic := range interfaces {
		if nic.Flags&net.FlagUp == 0 || len(nic.HardwareAddr) != 6 {
			continue
		}
		ips, _ := nic.Addrs()
		for _, a := range ips {
			ip, _, err := net.ParseCIDR(a.String())
			if err != nil || ip.To4() == nil || !ip.IsGlobalUnicast() {
				continue
			}
			if ip.Equal(tcp.IP) {
				return macText(nic.HardwareAddr), nil
			}
			if physical == nil && strings.HasPrefix(nic.Name, "en") {
				physical = nic.HardwareAddr
			}
		}
	}
	if physical == nil {
		return "", legacyFailure("旧版登录", "找不到可用的 IPv4 网卡")
	}
	return macText(physical), nil
}

func macText(b net.HardwareAddr) string {
	return fmt.Sprintf("%X-%X-%X", []byte(b[:2]), []byte(b[2:4]), []byte(b[4:6]))
}

// Encode values directly into the short-lived TLS write buffer. Avoid a
// request object that might get URL-logged, redirected, or retried.
func legacyField(dst, src []byte) []byte {
	const hex = "0123456789ABCDEF"
	for _, b := range src {
		if b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || strings.IndexByte("-._~", b) >= 0 {
			dst = append(dst, b)
		} else {
			dst = append(dst, '%', hex[b>>4], hex[b&15])
		}
	}
	return dst
}

func sendLogin(c net.Conn, o Options) error {
	host := o.Domain
	if host == "" || strings.ContainsAny(host, " \r\n\t/\\@?#\x00") {
		return legacyFailure("旧版登录", "请检查认证域，只填写网关主机名或 IP")
	}
	mac, err := gatewayMAC(c.LocalAddr())
	if err != nil {
		return err
	}
	req := make([]byte, 0, 2048)
	defer clear(req[:cap(req)])
	req = append(req, "GET /netextension/netextensionlogin.html?SelectLanguage=0&UserName="...)
	req = legacyField(req, []byte(o.Username))
	req = append(req, "&Password="...)
	req = legacyField(req, o.Password)
	req = append(req, "&MacAddress="...)
	req = append(req, mac...)
	req = append(req, "&SVN_Seco_AaA=1& HTTP/1.1\r\nAccept: */*\r\nAccept-Language: zh-cn\r\nUser-Agent: ZVPN/0.3 OS=Mac64\r\nHost: "...)
	req = append(req, host...)
	req = append(req, "\r\n\r\n"...)
	if len(req) > 1023 {
		return legacyFailure("旧版登录", "用户名或密码编码后过长")
	}
	if err = wire.WriteAll(c, req); err != nil {
		return legacyFailure("旧版登录", "发送请求时连接中断")
	}
	return nil
}

func readLogin(r io.Reader) (uint32, error) {
	// A direct binary response is normal even though the request is HTTPS.
	// Some proxies return an HTTP status page. Never follow redirects or
	// echo response headers, cookies or body in error messages.
	reader := bufio.NewReaderSize(r, 1024)
	head, err := reader.Peek(4)
	if err != nil {
		return 0, legacyFailure("旧版登录", "未收到登录响应，连接已关闭或超时")
	}
	var body io.Reader = reader
	if string(head) == "HTTP" {
		bounded := bufio.NewReader(io.LimitReader(reader, 32<<10))
		response, err := http.ReadResponse(bounded, nil)
		if err != nil {
			return 0, legacyFailure("旧版登录", "HTTP 响应格式错误")
		}
		if response.StatusCode != http.StatusOK {
			return 0, legacyFailure("旧版登录", "网关返回 HTTP "+strconv.Itoa(response.StatusCode))
		}
		body = response.Body
	}
	var data [56]byte
	defer clear(data[:])
	if _, err = io.ReadFull(body, data[:8]); err != nil || !bytes.Equal(data[:4], []byte{0xf0, 0xf0, 0xf0, 0xf0}) {
		return 0, legacyFailure("旧版登录", "网关返回了不支持的认证格式")
	}
	status := int32(binary.BigEndian.Uint32(data[4:8]))
	if status < 0 {
		return 0, legacyFailure("旧版登录", fmt.Sprintf("网关拒绝认证（状态码 %d），未自动重试", status))
	}
	if _, err = io.ReadFull(body, data[8:]); err != nil {
		return 0, legacyFailure("旧版登录", "认证响应不完整")
	}
	// The first word is a marker, then the fixed-width authorization record.
	record := data[4:]
	if binary.BigEndian.Uint32(record[24:]) != 0 {
		return 0, ErrEndpointComplianceRequired
	}
	if binary.BigEndian.Uint16(record[50:]) != 0 {
		return 0, legacyFailure("旧版登录", "网关要求额外验证，请使用官方客户端")
	}
	sid := binary.BigEndian.Uint32(record[40:])
	if sid == 0 || sid == 0xffffffff {
		return 0, legacyFailure("旧版登录", "网关未分配有效会话")
	}
	return sid, nil
}

func legacyLogin(ctx context.Context, o Options, dial func(context.Context) (net.Conn, error)) (*Session, error) {
	auth, err := dial(ctx)
	if err != nil {
		return nil, fmt.Errorf("authentication TLS: %w", err)
	}
	stop := context.AfterFunc(ctx, func() { auth.Close() })
	auth.SetDeadline(time.Now().Add(15 * time.Second))
	var sid uint32
	if err = ctx.Err(); err == nil {
		if err = sendLogin(auth, o); err == nil {
			sid, err = readLogin(auth)
		}
	}
	stop()
	auth.Close()
	if err != nil {
		return nil, err
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	tunnel, err := dial(ctx)
	if err != nil {
		return nil, fmt.Errorf("network extension TLS: %w", err)
	}
	s := &Session{control: tunnel, legacyID: sid, maxDuration: o.MaxDuration}
	if peer, ok := tunnel.RemoteAddr().(*net.TCPAddr); ok {
		s.Peers = []netip.Addr{peer.AddrPort().Addr().Unmap()}
	}
	cancel := context.AfterFunc(ctx, func() { tunnel.Close() })
	defer cancel()
	tunnel.SetDeadline(time.Now().Add(15 * time.Second))
	if err = s.configureLegacy(); err != nil {
		s.Close()
		return nil, err
	}
	tunnel.SetDeadline(time.Time{})
	s.started = time.Now()
	return s, nil
}
