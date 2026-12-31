package network

import (
	"net/netip"
	"testing"
)

func TestSplit(t *testing.T) {
	ip := netip.MustParseAddr
	prefix := netip.MustParsePrefix
	vip := ip("10.254.0.9")
	lan := []netip.Prefix{prefix("172.16.10.2/24")}
	gateway := []netip.Addr{ip("192.168.0.6")}
	in := []netip.Prefix{prefix("0.0.0.0/0"), prefix("172.16.10.0/24"), prefix("172.16.10.1/32"), prefix("192.168.0.0/16"), prefix("10.1.0.0/16"), prefix("10.1.0.0/16")}
	p, err := Choose(vip, in, nil, lan, gateway)
	if err != nil || p.Skipped != 4 || len(p.Routes) != 1 || p.Routes[0] != in[4] {
		t.Fatal(p, err)
	}
	if _, err = Choose(vip, in[1:], []netip.Prefix{prefix("10.2.1.1/32")}, lan, gateway); err == nil {
		t.Fatal("accepted destination outside gateway scope")
	}
	p, err = Choose(vip, in, []netip.Prefix{in[2]}, nil, gateway)
	if err != nil || len(p.Routes) != 1 {
		t.Fatal("proxy should allow overlapping IPs", err)
	}
	for _, v := range []string{"10.0.0.1/16", "0.0.0.0/0", "8.8.8.8", "10.0.0.1;", "::1", "10.0.0.0/7", "127.0.0.1"} {
		if _, err = ParseRoutes(v); err == nil {
			t.Errorf("accepted %q", v)
		}
	}
	if list, err := ParseRoutes("10.1.2.3, 10.0.0.0/8，10.1.2.3"); err != nil || len(list) != 2 {
		t.Fatal(list, err)
	}
}

func TestLocalVIP(t *testing.T) {
	vip := netip.MustParseAddr("192.168.2.40")
	local := []netip.Prefix{netip.MustParsePrefix("192.168.2.55/24")}
	requested := []netip.Prefix{netip.MustParsePrefix("10.0.0.5/32")}
	if _, err := Choose(vip, nil, requested, local, nil); err == nil {
		t.Fatal("VIP would take over an address in the local subnet")
	}
	if _, err := Choose(vip, nil, nil, nil, nil); err == nil {
		t.Fatal("connected without destinations")
	}
}
