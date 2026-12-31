package network

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"net/netip"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// Unix datagrams preserve packet boundaries like utun. No system route or
// administrator privileges are involved in this regression test.
func TestDevicePackets(t *testing.T) {
	pair, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_DGRAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, fd := range pair {
		defer unix.Close(fd)
		if err = unix.SetNonblock(fd, true); err != nil {
			t.Fatal(err)
		}
	}
	d := Device{fd: pair[0], packetFilter: packetFilter{vip: netip.MustParseAddr("10.2.0.6"), routes: []netip.Prefix{netip.MustParsePrefix("10.5.0.7/32")}}}
	frame := func(src, dst string) []byte {
		b := make([]byte, 24)
		binary.BigEndian.PutUint32(b, unix.AF_INET)
		b[4], b[7] = 0x45, 20
		copy(b[16:20], netip.MustParseAddr(src).AsSlice())
		copy(b[20:24], netip.MustParseAddr(dst).AsSlice())
		return b
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	out := frame("10.2.0.6", "10.5.0.7")
	for _, b := range [][]byte{{1}, frame("10.2.0.6", "10.5.0.8"), frame("10.2.0.8", "10.5.0.7"), out} {
		if _, err = unix.Write(pair[1], b); err != nil {
			t.Fatal(err)
		}
	}
	if b, e := d.Receive(ctx); e != nil || !bytes.Equal(b, out[4:]) {
		t.Fatal("unexpected packet", b, e)
	}
	reply := frame("10.5.0.7", "10.2.0.6")
	if d.Inject(reply[:8]) == nil || d.Inject(out[4:]) == nil {
		t.Fatal("bad packet accepted")
	}
	if err = d.Inject(frame("10.5.0.8", "10.2.0.6")[4:]); err != nil {
		t.Fatal(err)
	}
	if err = d.Inject(reply[4:]); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 128)
	n, e := unix.Read(pair[1], buf)
	if e != nil || !bytes.Equal(buf[:n], reply) {
		t.Fatal("invalid macOS frame", e)
	}
	cancel()
	if _, e := d.Receive(ctx); !errors.Is(e, context.Canceled) {
		t.Fatal("receive after cancellation", e)
	}
}
