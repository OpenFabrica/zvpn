package vpn

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sync"
	"time"

	"zvpn/third_party/univpn/wire"
)

func (s *Session) readLegacy() (wire.LegacyFrame, error) {
	f, err := wire.ReadLegacy(s.control)
	if err != nil {
		return wire.LegacyFrame{}, err
	}
	// Some gateway replies use a connection-scoped placeholder.
	if f.Session != s.legacyID && f.Session != 0 && f.Session != 0xffffffff {
		return wire.LegacyFrame{}, errors.New("different network extension session")
	}
	if f.Command == wire.LegacyRevoked {
		return wire.LegacyFrame{}, ErrSessionRevoked
	}
	return f, nil
}

func (s *Session) configureLegacy() error {
	for _, step := range []struct {
		cmd     uint16
		payload []byte
		stage   string
	}{
		{wire.LegacyACL, make([]byte, 4), "访问权限协商"},
		{wire.LegacyVIP, nil, "虚拟地址申请"},
	} {
		if err := wire.WriteLegacy(s.control, s.legacyID, step.cmd, step.payload); err != nil {
			return legacyFailure(step.stage, "发送请求失败")
		}
		for {
			f, err := s.readLegacy()
			if errors.Is(err, ErrSessionRevoked) {
				return err
			}
			if err != nil {
				return legacyFailure(step.stage, "网关未返回有效的数据帧")
			}
			if f.Command == wire.LegacyAlive {
				continue
			}
			if f.Command == wire.LegacyNoAddress {
				return legacyFailure(step.stage, "网关没有可分配的虚拟 IP")
			}
			if f.Command != step.cmd {
				return legacyFailure(step.stage, fmt.Sprintf("网关返回未支持的命令 %d", f.Command))
			}
			if step.cmd == wire.LegacyVIP {
				return s.legacyAssignment(f.Payload)
			}
			break
		}
	}
	return legacyFailure("虚拟地址申请", "未收到配置")
}

func (s *Session) legacyAssignment(p []byte) error {
	// Fixed 188-byte IPv4 configuration followed by at most 1024
	// network/mask/port records. Never turn a restricted resource into
	// a route for every port.
	const fixed = 188
	if len(p) < fixed {
		return legacyFailure("虚拟地址申请", fmt.Sprintf("配置长度异常（%d 字节）", len(p)))
	}
	if binary.BigEndian.Uint32(p[8:]) != 2 {
		return legacyFailure("虚拟地址申请", "该网关需要 DHCP 或其他分配方式，请使用官方客户端")
	}
	vip := netip.AddrFrom4([4]byte(p))
	if !vip.IsGlobalUnicast() || vip.As4()[0] == 0 {
		return legacyFailure("虚拟地址申请", "收到无效的 IPv4 地址")
	}
	n := int(binary.BigEndian.Uint32(p[184:]))
	if n > 1024 || len(p) < fixed+12*n {
		return legacyFailure("分流配置", "网关路由表不完整或超出限制")
	}
	var routes []netip.Prefix
	for row := p[fixed:]; n > 0; n, row = n-1, row[12:] {
		ones, bits := net.IPMask(row[4:8]).Size()
		if bits != 32 {
			return legacyFailure("分流配置", "网关返回了不连续的子网掩码")
		}
		if binary.BigEndian.Uint32(row[8:]) != 0 {
			return legacyFailure("分流配置", "该网关要求按端口限制访问，请使用官方客户端")
		}
		routes = append(routes, netip.PrefixFrom(netip.AddrFrom4([4]byte(row)), ones).Masked())
	}
	s.VIP = vip
	s.Routes = routes
	return nil
}

func (s *Session) legacyWrite(cmd uint16, p []byte) error {
	s.controlMu.Lock()
	defer s.controlMu.Unlock()
	s.control.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return wire.WriteLegacy(s.control, s.legacyID, cmd, p)
}

// One TLS socket carries IPv4 packets, keepalives and session events.
// The first failure stops the other pumps. No login or reconnect is retried.
func (s *Session) runLegacy(parent context.Context, send func([]byte) error, recv func(context.Context) ([]byte, error)) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	done := make(chan error, 3)
	var workers sync.WaitGroup
	start := func(fn func() error) { workers.Go(func() { done <- fn() }) }
	start(func() error {
		for {
			s.control.SetReadDeadline(time.Now().Add(60 * time.Second))
			f, err := s.readLegacy()
			if err != nil {
				return err
			}
			switch f.Command {
			case wire.LegacyAlive:
			case wire.LegacyIP:
				if len(f.Payload) < 20 {
					return errors.New("short IPv4 packet")
				}
				if err = send(f.Payload); err != nil {
					return err
				}
			default:
				return fmt.Errorf("unexpected network extension command %d", f.Command)
			}
		}
	})
	start(func() error {
		for {
			p, err := recv(ctx)
			if err != nil {
				return err
			}
			if err = ctx.Err(); err != nil {
				return err
			}
			if err = s.legacyWrite(wire.LegacyIP, p); err != nil {
				return err
			}
		}
	})
	start(func() error {
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-ticker.C:
				if err := s.legacyWrite(wire.LegacyAlive, nil); err != nil {
					return err
				}
			}
		}
	})
	var expiry <-chan time.Time
	if s.maxDuration > 0 {
		timeout := time.NewTimer(time.Until(s.started.Add(s.maxDuration)))
		defer timeout.Stop()
		expiry = timeout.C
	}
	var err error
	select {
	case <-parent.Done():
		err = parent.Err()
	case <-expiry:
		err = ErrSessionLimit
	case err = <-done:
	}
	cancel()
	s.Close()
	workers.Wait()
	s.legacyID = 0
	return err
}
