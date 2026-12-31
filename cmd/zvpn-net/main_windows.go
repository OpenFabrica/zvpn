package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/netip"
	"os"
	"strconv"
	"time"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
	"golang.zx2c4.com/wintun"
	"golang.zx2c4.com/wireguard/windows/tunnel/winipcfg"
	"zvpn/internal/network"
)

const (
	adapterName  = "ZVPN"
	tunnelMTU    = 1400
	ringCapacity = 4 << 20
	setupTimeout = 30 * time.Second
)

var (
	errRoute   = errors.New("路由冲突，请缩小分流范围或改用本地代理")
	errAdapter = errors.New("无法创建虚拟网卡，请重试或改用本地代理")
)

var adapterID = windows.GUID{Data1: 0x6f1d5c52, Data2: 0x3b0e, Data3: 0x4c55, Data4: [8]byte{0x9a, 0x41, 0x5a, 0x56, 0x50, 0x4e, 0x00, 0x01}}

func main() {
	if err := run(); err != nil {
		os.Exit(1)
	}
}

func run() error {
	if !windows.GetCurrentProcessToken().IsElevated() || len(os.Args) != 3 {
		return errors.New("requires ZVPN authorization")
	}
	callerID, err := strconv.ParseUint(os.Args[2], 10, 32)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), setupTimeout)
	defer cancel()
	conn, err := winio.DialPipeContext(ctx, os.Args[1])
	if err != nil {
		return err
	}
	defer conn.Close()
	if server, err := network.PipePeer(conn, windows.GetNamedPipeServerProcessId); err != nil || uint64(server) != callerID {
		return errors.New("caller mismatch")
	}
	conn.SetDeadline(time.Now().Add(setupTimeout))
	reader := bufio.NewReaderSize(conn, 1<<16)
	request, err := network.ReadFrame(reader)
	if err != nil {
		return err
	}
	var plan network.Plan
	if err = json.Unmarshal(request, &plan); err != nil {
		return err
	}
	adapter, err := createAdapter(plan)
	if err != nil {
		return errors.Join(reply(conn, network.SetupResult{Problem: err.Error()}), err)
	}
	defer adapter.Close()
	session, err := adapter.StartSession(ringCapacity)
	if err != nil {
		return errors.Join(reply(conn, network.SetupResult{Problem: errAdapter.Error()}), err)
	}
	defer session.End()
	if err = reply(conn, network.SetupResult{InterfaceName: adapterName}); err != nil {
		return err
	}
	conn.SetDeadline(time.Time{})
	return relayPackets(conn, reader, session)
}

func reply(conn net.Conn, result network.SetupResult) error {
	encoded, err := json.Marshal(result)
	if err != nil {
		return err
	}
	return network.WriteFrame(conn, encoded)
}

func createAdapter(plan network.Plan) (*wintun.Adapter, error) {
	local, err := network.LocalNetworks()
	if err != nil {
		return nil, errAdapter
	}
	checked, err := network.Choose(plan.VIP, nil, plan.Routes, local, nil)
	if err != nil || checked.Skipped > 0 {
		return nil, errRoute
	}
	adapter, err := wintun.CreateAdapter(adapterName, adapterName, &adapterID)
	if err != nil {
		return nil, errAdapter
	}
	if err = configureAdapter(winipcfg.LUID(adapter.LUID()), checked); err != nil {
		adapter.Close()
		return nil, errRoute
	}
	return adapter, nil
}

func configureAdapter(luid winipcfg.LUID, plan network.Plan) error {
	settings, err := luid.IPInterface(windows.AF_INET)
	if err != nil {
		return err
	}
	settings.NLMTU = tunnelMTU
	settings.DadTransmits = 0
	settings.SitePrefixLength = 0
	if err = settings.Set(); err != nil {
		return err
	}
	if err = luid.AddIPAddress(netip.PrefixFrom(plan.VIP, 32)); err != nil {
		return err
	}
	for _, route := range plan.Routes {
		if err = luid.AddRoute(route, netip.IPv4Unspecified(), 0); err != nil {
			return err
		}
	}
	return nil
}

func relayPackets(conn net.Conn, reader *bufio.Reader, session wintun.Session) error {
	stopEvent, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(stopEvent)
	outboundDone := make(chan struct{})
	go func() {
		defer close(outboundDone)
		defer conn.Close()
		sendOutbound(conn, session, stopEvent)
	}()
	err = receiveInbound(reader, session)
	windows.SetEvent(stopEvent)
	conn.Close()
	<-outboundDone
	return err
}

func sendOutbound(conn net.Conn, session wintun.Session, stopEvent windows.Handle) {
	events := []windows.Handle{stopEvent, session.ReadWaitEvent()}
	for {
		packet, err := session.ReceivePacket()
		if errors.Is(err, windows.ERROR_NO_MORE_ITEMS) {
			signaled, err := windows.WaitForMultipleObjects(events, false, windows.INFINITE)
			if err != nil || signaled == windows.WAIT_OBJECT_0 {
				return
			}
			continue
		}
		if err != nil {
			return
		}
		err = network.WriteFrame(conn, packet)
		session.ReleaseReceivePacket(packet)
		if err != nil {
			return
		}
	}
}

func receiveInbound(reader *bufio.Reader, session wintun.Session) error {
	for {
		packet, err := network.ReadFrame(reader)
		if err != nil {
			return err
		}
		buffer, err := session.AllocateSendPacket(len(packet))
		if errors.Is(err, windows.ERROR_BUFFER_OVERFLOW) {
			continue
		}
		if err != nil {
			return err
		}
		copy(buffer, packet)
		session.SendPacket(buffer)
	}
}
