// zvpn-net runs once, only after macOS authorization. It has no TLS or
// credential code. The caller owns the only remaining utun descriptor.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strconv"
	"time"

	"golang.org/x/sys/unix"
	"zvpn/internal/network"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	if os.Geteuid() != 0 || len(os.Args) != 4 {
		return errors.New("requires ZVPN authorization")
	}
	pid, e1 := strconv.Atoi(os.Args[2])
	uid, e2 := strconv.Atoi(os.Args[3])
	if e1 != nil || e2 != nil || pid <= 1 || uid <= 0 {
		return errors.New("invalid caller")
	}
	c, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: os.Args[1], Net: "unix"})
	if err != nil {
		return err
	}
	defer c.Close()
	caller, user, err := network.Peer(c)
	if err != nil || caller != pid || user != uid {
		return errors.New("caller mismatch")
	}
	c.SetDeadline(time.Now().Add(30 * time.Second))
	var plan network.Plan
	if err = json.NewDecoder(c).Decode(&plan); err != nil {
		return err
	}
	local, err := network.LocalNetworks()
	if err != nil {
		return err
	}
	checked, err := network.Choose(plan.VIP, nil, plan.Routes, local, nil)
	if err != nil || checked.Skipped > 0 {
		return errors.New("route conflict")
	}
	// Closing the socket on any failure removes the temporary device and its
	// interface routes. Never delete or modify an existing route.
	fd, err := unix.Socket(unix.AF_SYSTEM, unix.SOCK_DGRAM, 2)
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	unix.CloseOnExec(fd)
	var info unix.CtlInfo
	copy(info.Name[:], "com.apple.net.utun_control")
	if err = unix.IoctlCtlInfo(fd, &info); err != nil {
		return err
	}
	if err = unix.Connect(fd, &unix.SockaddrCtl{ID: info.Id}); err != nil {
		return err
	}
	name, err := network.InterfaceName(fd)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	ip := checked.VIP.String()
	if err = exec.CommandContext(ctx, "/sbin/ifconfig", name, "inet", ip, ip, "netmask", "255.255.255.255", "mtu", "1400", "up").Run(); err != nil {
		return errors.New("ifconfig failed")
	}
	for _, r := range checked.Routes {
		if err = exec.CommandContext(ctx, "/sbin/route", "-n", "add", "-net", r.String(), "-interface", name).Run(); err != nil {
			return errors.New("route conflict")
		}
	}
	_, _, err = c.WriteMsgUnix([]byte{1}, unix.UnixRights(fd), nil)
	return err
}
