package network

import (
	"encoding/binary"
	"net/netip"
	"testing"
)

func TestPacketFilterRejectsMalformedPackets(t *testing.T) {
	filter := Plan{VIP: netip.MustParseAddr("10.2.0.6"), Routes: []netip.Prefix{netip.MustParsePrefix("10.5.0.0/24")}}.PacketFilter()
	packet := make([]byte, 20)
	packet[0] = 0x45
	binary.BigEndian.PutUint16(packet[2:], 20)
	copy(packet[12:], []byte{10, 5, 0, 7, 10, 2, 0, 6})
	if isAccepted, err := filter.AcceptsInbound(packet); err != nil || !isAccepted {
		t.Fatal("valid packet rejected", err)
	}
	wrongLength := append([]byte(nil), packet...)
	wrongLength[3] = 60
	for _, malformed := range [][]byte{nil, {0x45}, packet[:19], wrongLength} {
		if isAccepted, err := filter.AcceptsInbound(malformed); err == nil || isAccepted {
			t.Fatalf("accepted %v", malformed)
		}
	}
	outside := append([]byte(nil), packet...)
	outside[13] = 6
	if isAccepted, err := filter.AcceptsInbound(outside); err != nil || isAccepted {
		t.Fatal("accepted a source outside the routes", err)
	}
}
