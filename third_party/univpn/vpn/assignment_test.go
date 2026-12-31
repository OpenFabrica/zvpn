package vpn

import (
	"testing"
	"zvpn/third_party/univpn/wire"
)

func TestInvalidAssignments(t *testing.T) {
	ip := wire.TLV{Type: 1, Value: []byte{10, 1, 2, 3, 32}}
	for _, v := range [][]wire.TLV{
		nil, {ip, ip}, {{Type: 1, Value: []byte{127, 0, 0, 1, 8}}},
		{ip, {Type: 6, Value: []byte{1, 2, 3}}},
		{ip, {Type: 6, Value: []byte{1, 2, 3, 4, 33}}},
	} {
		var s Session
		if s.assign(v) == nil {
			t.Fatal("accepted invalid address or route list", v)
		}
	}
}
