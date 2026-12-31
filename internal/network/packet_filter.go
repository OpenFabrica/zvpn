package network

import (
	"encoding/binary"
	"errors"
	"net/netip"
	"slices"
)

type packetFilter struct {
	vip    netip.Addr
	routes []netip.Prefix
}

func (f packetFilter) isRouted(ip netip.Addr) bool {
	return slices.ContainsFunc(f.routes, func(route netip.Prefix) bool { return route.Contains(ip) })
}

func (f packetFilter) acceptsOutbound(packet []byte) bool {
	return isIPv4Packet(packet) && netip.AddrFrom4([4]byte(packet[12:16])) == f.vip && f.isRouted(netip.AddrFrom4([4]byte(packet[16:20])))
}

func (f packetFilter) acceptsInbound(packet []byte) (bool, error) {
	if !isIPv4Packet(packet) || netip.AddrFrom4([4]byte(packet[16:20])) != f.vip {
		return false, errors.New("invalid tunnel packet")
	}
	return f.isRouted(netip.AddrFrom4([4]byte(packet[12:16]))), nil
}

func isIPv4Packet(packet []byte) bool {
	return len(packet) >= 20 && packet[0]>>4 == 4 && packet[0]&15 >= 5 && int(packet[0]&15)*4 <= len(packet) && int(binary.BigEndian.Uint16(packet[2:])) == len(packet)
}
