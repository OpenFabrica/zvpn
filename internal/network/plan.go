// Package network limits the system tunnel to requested destinations and
// keeps the gateway and the machine's existing connected networks reachable.
package network

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"
)

var private = []netip.Prefix{
	netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.168.0.0/16"),
}

type Plan struct {
	VIP     netip.Addr
	Routes  []netip.Prefix
	Skipped int
}

func ParseRoutes(value string) ([]netip.Prefix, error) {
	var result []netip.Prefix
	for _, item := range strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == '，' || r == ' ' || r == '\n' || r == '\t' }) {
		if !strings.Contains(item, "/") {
			item += "/32"
		}
		p, err := netip.ParsePrefix(item)
		if err != nil || !allowed(p) || p != p.Masked() {
			return nil, errors.New("请填写规范的 IPv4 内网地址或网段，如 10.20.0.0/16")
		}
		if !slices.Contains(result, p) {
			result = append(result, p)
		}
	}
	if len(result) > 256 {
		return nil, errors.New("最多允许 256 条分流网段")
	}
	return result, nil
}

func allowed(p netip.Prefix) bool {
	for _, block := range private {
		if p.Bits() >= block.Bits() && block.Contains(p.Addr()) {
			return true
		}
	}
	return false
}

func LocalNetworks() ([]netip.Prefix, error) {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil, err
	}
	var local []netip.Prefix
	for _, addr := range addrs {
		if p, e := netip.ParsePrefix(addr.String()); e == nil && p.Addr().Is4() && p.Bits() > 0 {
			local = append(local, p)
		}
	}
	return local, nil
}

// Choose intersects an optional user restriction with the gateway list.
// A more general route does not beat a directly connected subnet. Equal and
// more specific routes would steal its traffic and must be skipped.
func Choose(vip netip.Addr, advertised, requested, local []netip.Prefix, peers []netip.Addr) (Plan, error) {
	plan := Plan{VIP: vip}
	if !vip.Is4() || !vip.IsGlobalUnicast() || vip.As4()[0] == 0 || slices.Contains(peers, vip) {
		return plan, errors.New("网关分配的虚拟 IP 无效")
	}
	for _, l := range local {
		if l.Contains(vip) {
			return plan, errors.New("虚拟 IP 与本机地址冲突，请改用本地代理")
		}
	}
	candidates := advertised
	if len(requested) > 0 {
		candidates = requested
		if len(advertised) > 0 {
			for _, r := range requested {
				if !slices.ContainsFunc(advertised, func(p netip.Prefix) bool { return p.Contains(r.Addr()) && p.Bits() <= r.Bits() }) {
					return plan, fmt.Errorf("%s 不在网关下发的范围内", r)
				}
			}
		}
	}
	for _, r := range candidates {
		if !allowed(r) || r != r.Masked() || slices.ContainsFunc(peers, r.Contains) ||
			slices.ContainsFunc(local, func(l netip.Prefix) bool {
				return l.Contains(r.Addr()) && r.Bits() >= l.Bits() || r.Contains(l.Addr()) && l.Bits() == 32
			}) {
			plan.Skipped++
			continue
		}
		if !slices.Contains(plan.Routes, r) {
			plan.Routes = append(plan.Routes, r)
		}
	}
	if len(plan.Routes) == 0 {
		if len(candidates) == 0 {
			return plan, errors.New("网关未下发分流网段，请在高级设置中填写内网 IP 或网段")
		}
		return plan, errors.New("没有可用的私有网段，请手动指定内网范围。同网段冲突可改用本地代理。")
	}
	if len(plan.Routes) > 256 {
		return plan, errors.New("网关路由过多，请在高级设置中指定所需内网范围")
	}
	return plan, nil
}
