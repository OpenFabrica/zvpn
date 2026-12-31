package network

import (
	"errors"
	"golang.org/x/sys/unix"
	"net"
)

// Both sides authenticate the local peer before handing off an interface.
func Peer(c *net.UnixConn) (pid, uid int, err error) {
	raw, err := c.SyscallConn()
	if err != nil {
		return 0, 0, err
	}
	var inner error
	err = raw.Control(func(fd uintptr) {
		var cred *unix.Xucred
		cred, inner = unix.GetsockoptXucred(int(fd), unix.SOL_LOCAL, unix.LOCAL_PEERCRED)
		if inner == nil {
			uid = int(cred.Uid)
			pid, inner = unix.GetsockoptInt(int(fd), unix.SOL_LOCAL, unix.LOCAL_PEERPID)
		}
	})
	return pid, uid, errors.Join(err, inner)
}

func InterfaceName(fd int) (string, error) {
	// SYSPROTO_CONTROL, UTUN_OPT_IFNAME from macOS <net/if_utun.h>.
	name, err := unix.GetsockoptString(fd, 2, 2)
	if err != nil || len(name) < 5 || name[:4] != "utun" {
		return "", errors.New("invalid utun interface")
	}
	for _, r := range name[4:] {
		if r < '0' || r > '9' {
			return "", errors.New("invalid utun number")
		}
	}
	return name, nil
}
