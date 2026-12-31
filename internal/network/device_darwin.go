package network

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

type Device struct {
	Name   string
	fd     int
	vip    netip.Addr
	routes []netip.Prefix
}

// Set by the app build to the exact helper binary built with it.
// A bare go run is intentionally limited to the unprivileged proxy.
var embeddedHelper []byte

func HasHelper() bool { return len(embeddedHelper) > 0 }

// The command is constant apart from a digest. Paths are passed as AppleScript
// arguments and shell-quoted by AppleScript. Check the staged copy so replacing
// the source during the authorization prompt cannot change what runs as root.
const authorize = `on run argv
 set cmd to "set -eu; umask 077; d=$(/usr/bin/mktemp -d /private/var/tmp/zvpn.XXXXXXXX); trap '/bin/rm -f \"$d/net\"; /bin/rmdir \"$d\"' EXIT; /bin/cp " & quoted form of (item 1 of argv) & " \"$d/net\"; cd \"$d\"; echo '" & item 2 of argv & "  net' | /usr/bin/shasum -a 256 -c - >/dev/null; /bin/chmod 700 net; ./net " & quoted form of (item 3 of argv) & " " & quoted form of (item 4 of argv) & " " & quoted form of (item 5 of argv)
 do shell script cmd with administrator privileges
end run`

func Open(ctx context.Context, plan Plan) (*Device, error) {
	if !HasHelper() {
		return nil, errors.New("缺少网络组件，请使用打包的 ZVPN.app")
	}
	dir, err := os.MkdirTemp("/private/tmp", "zvpn-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "zvpn-net")
	if err = os.WriteFile(path, embeddedHelper, 0600); err != nil {
		return nil, err
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(embeddedHelper))
	address := filepath.Join(dir, "control")
	l, err := net.ListenUnix("unix", &net.UnixAddr{Net: "unix", Name: address})
	if err != nil {
		return nil, err
	}
	defer l.Close()
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/bin/osascript", "-e", authorize, path, digest, address, strconv.Itoa(os.Getpid()), strconv.Itoa(os.Getuid()))
	done := make(chan error, 1)
	go func() {
		out, err := cmd.CombinedOutput()
		if err != nil {
			switch {
			case strings.Contains(string(out), "-128"):
				err = errors.New("已取消系统授权")
			case strings.Contains(string(out), "route conflict"):
				err = errors.New("路由冲突，请缩小分流范围或改用本地代理")
			default:
				err = errors.New("无法创建隧道，请检查系统授权或改用本地代理")
			}
		}
		done <- err
		l.Close()
	}()
	c, err := l.AcceptUnix()
	if err != nil {
		if e := <-done; e != nil {
			return nil, e
		}
		return nil, err
	}
	defer c.Close()
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	c.SetDeadline(time.Now().Add(35 * time.Second))
	_, uid, err := Peer(c)
	if err != nil || uid != 0 {
		return nil, errors.New("网络组件身份验证失败")
	}
	if err = json.NewEncoder(c).Encode(plan); err != nil {
		return nil, err
	}
	fd, err := receiveFD(c)
	if e := <-done; e != nil {
		if err == nil {
			unix.Close(fd)
		}
		return nil, e
	}
	if err != nil {
		return nil, err
	}
	name, err := InterfaceName(fd)
	if err == nil {
		err = unix.SetNonblock(fd, true)
	}
	if err != nil {
		unix.Close(fd)
		return nil, err
	}
	return &Device{name, fd, plan.VIP, plan.Routes}, nil
}

func receiveFD(c *net.UnixConn) (int, error) {
	data, control := make([]byte, 1), make([]byte, unix.CmsgSpace(4))
	n, oob, _, _, err := c.ReadMsgUnix(data, control)
	if err != nil {
		return -1, err
	}
	msgs, err := unix.ParseSocketControlMessage(control[:oob])
	if err != nil || len(msgs) != 1 {
		return -1, errors.New("missing utun descriptor")
	}
	fds, err := unix.ParseUnixRights(&msgs[0])
	if err != nil || len(fds) != 1 || n != 1 || data[0] != 1 {
		for _, fd := range fds {
			unix.Close(fd)
		}
		return -1, errors.New("invalid utun descriptor")
	}
	unix.CloseOnExec(fds[0])
	return fds[0], nil
}

// Close only after both packet pumps have joined, avoiding descriptor reuse.
func (d *Device) Close() { unix.Close(d.fd) }

func (d *Device) Receive(ctx context.Context) ([]byte, error) {
	buf := make([]byte, 2048)
	poll := []unix.PollFd{{Fd: int32(d.fd), Events: unix.POLLIN}}
	for ctx.Err() == nil {
		n, err := unix.Poll(poll, 200)
		if err == unix.EINTR || err == nil && n == 0 {
			continue
		}
		if err != nil {
			return nil, err
		}
		n, err = unix.Read(d.fd, buf)
		if err == unix.EAGAIN || err == unix.EINTR {
			continue
		}
		if err != nil {
			return nil, err
		}
		if n == 0 {
			return nil, errors.New("utun closed")
		}
		if n < 24 || binary.BigEndian.Uint32(buf) != unix.AF_INET || !validIPv4(buf[4:n]) || netip.AddrFrom4([4]byte(buf[16:20])) != d.vip {
			continue
		}
		dest := netip.AddrFrom4([4]byte(buf[20:24]))
		if d.allowed(dest) {
			return buf[4:n], nil
		}
	}
	return nil, ctx.Err()
}

func (d *Device) allowed(ip netip.Addr) bool {
	for _, p := range d.routes {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

func validIPv4(p []byte) bool {
	return len(p) >= 20 && p[0]>>4 == 4 && p[0]&15 >= 5 && int(p[0]&15)*4 <= len(p) && int(binary.BigEndian.Uint16(p[2:])) == len(p)
}

func (d *Device) Inject(p []byte) error {
	if !validIPv4(p) || netip.AddrFrom4([4]byte(p[16:20])) != d.vip {
		return errors.New("invalid tunnel packet")
	}
	// Do not inject traffic claiming to be from outside the split routes.
	if !d.allowed(netip.AddrFrom4([4]byte(p[12:16]))) {
		return nil
	}
	b := make([]byte, len(p)+4)
	binary.BigEndian.PutUint32(b, unix.AF_INET)
	copy(b[4:], p)
	n, err := unix.Write(d.fd, b)
	if err == unix.EAGAIN || err == unix.ENOBUFS {
		return nil
	}
	if err == nil && n != len(b) {
		return errors.New("incomplete utun write")
	}
	return err
}
