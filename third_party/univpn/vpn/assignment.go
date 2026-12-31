package vpn

import (
	"errors"
	"net/netip"

	"zvpn/third_party/univpn/wire"
)

// Assignment metadata is untrusted. The caller separately applies local
// network policy before accepting any prefix for routing.
func (s *Session) assign(fields []wire.TLV) error {
	for _, f := range fields {
		switch f.Type {
		case 1:
			if s.VIP.IsValid() || len(f.Value) != 5 || f.Value[4] > 32 {
				return errors.New("invalid VPN address assignment")
			}
			s.VIP = netip.AddrFrom4([4]byte(f.Value))
		case 6:
			if len(f.Value)%5 != 0 {
				return errors.New("invalid split route payload")
			}
			for b := f.Value; len(b) > 0; b = b[5:] {
				if b[4] > 32 || len(s.Routes) >= 1024 {
					return errors.New("invalid split route list")
				}
				prefix := netip.PrefixFrom(netip.AddrFrom4([4]byte(b)), int(b[4]))
				s.Routes = append(s.Routes, prefix.Masked())
			}
		}
	}
	if !s.VIP.IsGlobalUnicast() || s.VIP.As4()[0] == 0 {
		return errors.New("invalid VPN virtual IP")
	}
	return nil
}
