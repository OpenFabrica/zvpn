package tunnel

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"testing"
	"time"

	"gvisor.dev/gvisor/pkg/tcpip"
	"gvisor.dev/gvisor/pkg/tcpip/adapters/gonet"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv4"
	"zvpn/third_party/univpn/netstack"
	"zvpn/third_party/univpn/wire"
)

// The test gateway never opens a non-loopback socket. Its echo service
// runs in a separate user-space IPv4 stack.
func gateway(t *testing.T, addr string) (net.Listener, string) {
	t.Helper()
	srv := httptest.NewTLSServer(http.NotFoundHandler())
	cfg := srv.TLS.Clone()
	sum := sha256.Sum256(srv.Certificate().Raw)
	srv.Close()
	l, err := tls.Listen("tcp4", addr, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	return l, hex.EncodeToString(sum[:])
}

func serveOne(ctx context.Context, l net.Listener, separate bool) error {
	ctl, err := l.Accept()
	if err != nil {
		return err
	}
	first := ctl
	defer first.Close()
	stop := context.AfterFunc(ctx, func() { first.Close() })
	defer stop()
	first.SetDeadline(time.Now().Add(2 * time.Minute))
	if _, err = io.ReadFull(first, make([]byte, 340)); err != nil {
		return err
	}
	if separate {
		data := make([]byte, 536)
		copy(data, []byte{0xfe, 0xfc, 0xef, 0xbe, 0xc1, 0x92, 0xa4, 0xd6, 0xff, 0xff, 0xff, 0xff, 0, 0x1d, 2, 8})
		if err = wire.WriteAll(first, data); err != nil {
			return err
		}
		first.SetReadDeadline(time.Now().Add(2 * time.Second))
		if n, err := first.Read(make([]byte, 1)); n != 0 || !errors.Is(err, io.EOF) {
			return errors.New("expected clean end of discovery connection")
		}
		return serveLegacy(ctx, l)
	} else if err = wire.Write(ctl, wire.FirstConnect, make([]byte, 4)); err != nil {
		return err
	}
	auth, err := wire.Expect(ctl, wire.Auth)
	if err != nil {
		return err
	}
	if !bytes.Contains(auth, []byte("demo\x00")) || !bytes.Contains(auth, []byte("sample-only\x00")) {
		return wire.Write(ctl, wire.Auth, []byte{0, 0, 0, 2, 0, 0, 0, 0})
	}
	if err = wire.Write(ctl, wire.Auth, wire.AppendTLV([]byte{0, 0, 0, 1, 0, 0, 0, 0}, 2, []byte{1})); err != nil {
		return err
	}
	code, err := wire.Expect(ctl, wire.SecondAuth)
	if err != nil {
		return err
	}
	if len(code) != 33 || string(code[1:7]) != "123456" {
		return errors.New("wrong OTP")
	}
	token := bytes.Repeat([]byte{0x42}, 32)
	if err = wire.Write(ctl, wire.Auth, wire.AppendTLV(make([]byte, 8), 3, token)); err != nil {
		return err
	}
	if _, err = wire.Expect(ctl, wire.RequestVIP); err != nil {
		return err
	}
	a := wire.AppendTLV(make([]byte, 4), 1, []byte{10, 253, 247, 221, 32})
	if err = wire.Write(ctl, wire.RequestVIP, wire.AppendTLV(a, 6, []byte{10, 253, 247, 222, 32})); err != nil {
		return err
	}
	data, err := l.Accept()
	if err != nil {
		return err
	}
	defer data.Close()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stopData := context.AfterFunc(ctx, func() { data.Close() })
	defer stopData()
	if tok, err := wire.Expect(data, wire.DataConnect); err != nil || !bytes.Equal(tok, token) {
		return errors.New("bad token")
	}
	remote, err := echoNetwork()
	if err != nil {
		return err
	}
	defer remote.Close()
	if err = wire.Write(data, wire.DataConnect, []byte{0}); err != nil {
		return err
	}
	ctl.SetDeadline(time.Time{})
	go func() {
		defer cancel()
		for {
			f, e := wire.Read(ctl)
			if e != nil || f.Command != wire.Keepalive {
				return
			}
			if wire.Write(ctl, f.Command, f.Payload) != nil {
				return
			}
		}
	}()
	go func() {
		defer cancel()
		for {
			p, e := remote.Receive(ctx)
			if e != nil || wire.Write(data, wire.DataPacket, append(make([]byte, 8), p...)) != nil {
				return
			}
		}
	}()
	for {
		f, e := wire.Read(data)
		if e != nil {
			return e
		}
		switch f.Command {
		case wire.DataAlive:
			if e = wire.Write(data, wire.DataAlive, nil); e != nil {
				return e
			}
		case wire.DataPacket:
			if len(f.Payload) < 28 {
				return errors.New("short packet")
			}
			if e = remote.Inject(f.Payload[8:]); e != nil {
				return e
			}
		default:
			return errors.New("unexpected packet")
		}
	}
}

func TestManualGateway(t *testing.T) {
	if os.Getenv("ZVPN_MANUAL_GATEWAY") != "1" {
		t.Skip("opt in to the interactive loopback fixture")
	}
	l, pin := gateway(t, "127.0.0.1:18543")
	t.Logf("demo gateway %s, test SHA-256 %s", l.Addr(), pin)
	ctx, cancel := signal.NotifyContext(t.Context(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { l.Close() })
	defer stop()
	for ctx.Err() == nil {
		if err := serveOne(ctx, l, os.Getenv("ZVPN_TEST_LEGACY") == "1"); ctx.Err() == nil && err != nil && !errors.Is(err, io.EOF) {
			t.Log(err)
		}
	}
}

type fakeVault struct {
	key string
	pwd []byte
}

func (v *fakeVault) Set(key string, b []byte) error { v.key = key; v.pwd = bytes.Clone(b); return nil }
func (v *fakeVault) Get(key string) ([]byte, error) {
	if v.key != key {
		return nil, errors.New("missing")
	}
	return bytes.Clone(v.pwd), nil
}
func (v *fakeVault) Delete(string) error { v.key = ""; v.pwd = nil; return nil }

func TestLoginAndTearDown(t *testing.T) {
	l, pin := gateway(t, "127.0.0.1:0")
	port, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, number, _ := net.SplitHostPort(port.Addr().String())
	port.Close()
	v := &fakeVault{}
	for _, scenario := range []string{"invalid pin", "wrong password", "cancel OTP", "login", "keychain", "separate discovery"} {
		t.Run(scenario, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			req := Request{Gateway: l.Addr().String(), Settings: Settings{Username: "demo", Pin: pin, Proxy: true, Port: number}, Password: []byte("sample-only"), Remember: true}
			switch scenario {
			case "invalid pin":
				req.Pin = strings.Repeat("0", 64)
			case "wrong password":
				req.Password = []byte("wrong")
			case "keychain":
				req.Password = nil
				req.UseStored = true
			}
			stats := &Stats{}
			gatewayDone := make(chan error, 1)
			go func() { gatewayDone <- serveOne(ctx, l, scenario == "separate discovery") }()
			ready := make(chan Status, 1)
			done := make(chan error, 1)
			go func() {
				done <- Run(ctx, req, v, stats, func(st Status) {
					if st.Stage == Challenge {
						if scenario == "cancel OTP" {
							cancel()
							return
						}
						go func() {
							select {
							case st.OTP <- []byte("123456"):
							case <-ctx.Done():
							}
						}()
					}
					if st.Stage == Connected {
						ready <- st
					}
				})
			}()
			if scenario == "login" || scenario == "keychain" || scenario == "separate discovery" {
				var st Status
				select {
				case st = <-ready:
				case e := <-done:
					t.Fatalf("connect failed: %v", e)
				case <-ctx.Done():
					t.Fatal(ctx.Err())
				}
				if st.Address != "10.253.247.221" || len(st.Routes) != 1 || st.Routes[0].String() != "10.253.247.222/32" {
					t.Fatal(st)
				}
				c, e := net.DialTimeout("tcp", st.Endpoint, time.Second)
				if e != nil {
					t.Fatal(e)
				}
				defer c.Close()
				c.SetDeadline(time.Now().Add(3 * time.Second))
				fmt.Fprint(c, "CONNECT 10.253.247.222:2222 HTTP/1.1\r\nHost: 10.253.247.222:2222\r\n\r\n")
				reader := bufio.NewReader(c)
				response, e := http.ReadResponse(reader, nil)
				if e != nil || response.StatusCode != 200 {
					t.Fatal(response, e)
				}
				fmt.Fprint(c, "payload")
				b := make([]byte, 7)
				if _, e = io.ReadFull(reader, b); e != nil || string(b) != "payload" {
					t.Fatal(e, string(b))
				}
				if stats.Up.Load() == 0 || stats.Down.Load() == 0 {
					t.Fatal("missing traffic")
				}
				cancel()
				select {
				case e = <-done:
					if !errors.Is(e, context.Canceled) {
						t.Fatal(e)
					}
				case <-time.After(4 * time.Second):
					t.Fatal("disconnect hung")
				}
				if v.key != req.Key() || string(v.pwd) != "sample-only" {
					t.Fatal("incorrect vault entry")
				}
				reopened, err := net.Listen("tcp4", st.Endpoint)
				if err != nil {
					t.Fatal(err)
				}
				reopened.Close()
			} else {
				e := <-done
				if e == nil || v.key != "" || scenario == "invalid pin" && !strings.Contains(e.Error(), "证书") || scenario == "wrong password" && !strings.Contains(e.Error(), "被拒绝") {
					t.Fatal(e)
				}
			}
			if !bytes.Equal(req.Password, make([]byte, len(req.Password))) {
				t.Fatal("password not cleared")
			}
			select {
			case <-gatewayDone:
			case <-time.After(3 * time.Second):
				t.Fatal("gateway connection stayed open")
			}
		})
	}
}

func echoNetwork() (*netstack.Network, error) {
	remote, err := netstack.New(netip.MustParseAddr("10.253.247.222"), 1400)
	if err != nil {
		return nil, err
	}
	echo, err := gonet.ListenTCP(remote.Stack, tcpip.FullAddress{NIC: 1, Addr: tcpip.AddrFromSlice(remote.IP.AsSlice()), Port: 2222}, ipv4.ProtocolNumber)
	if err != nil {
		remote.Close()
		return nil, err
	}
	go func() {
		for {
			conn, e := echo.Accept()
			if e != nil {
				return
			}
			go func() { defer conn.Close(); io.Copy(conn, conn) }()
		}
	}()

	return remote, nil
}

// This fixture independently checks the bytes of the earlier wire format:
// HTTPS login followed by a separate ACL/VIP and packet channel.
func serveLegacy(ctx context.Context, l net.Listener) error {
	auth, err := l.Accept()
	if err != nil {
		return err
	}
	defer auth.Close()
	auth.SetDeadline(time.Now().Add(6 * time.Second))
	req, err := http.ReadRequest(bufio.NewReader(auth))
	if err != nil {
		return errors.New("invalid legacy request")
	}
	q := req.URL.Query()
	if req.Method != "GET" || req.URL.Path != "/netextension/netextensionlogin.html" || req.Host != "127.0.0.1" || q.Get("UserName") != "demo" || q.Get("Password") != "sample-only" || q.Get("SVN_Seco_AaA") != "1" || q.Get("MacAddress") != "0000-0000-0000" {
		return errors.New("wrong legacy credentials or headers")
	}
	var reply [1024]byte
	binary.BigEndian.PutUint32(reply[:], 0xf0f0f0f0)
	const sid = 0x24681035
	binary.BigEndian.PutUint32(reply[44:], sid)
	if _, err = auth.Write(reply[:]); err != nil {
		return err
	}
	auth.Close()
	stream, err := l.Accept()
	if err != nil {
		return err
	}
	defer stream.Close()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { stream.Close() })
	defer stop()
	stream.SetDeadline(time.Now().Add(5 * time.Second))
	expected, _ := hex.DecodeString("fefcefbec192a4d6246810350006000400000000")
	data := make([]byte, len(expected))
	if _, err = io.ReadFull(stream, data); err != nil || !bytes.Equal(data, expected) {
		return errors.New("legacy ACL request mismatch")
	}
	if _, err = stream.Write(data); err != nil {
		return err
	}
	expected, _ = hex.DecodeString("fefcefbec192a4d62468103500030000")
	if _, err = io.ReadFull(stream, data[:16]); err != nil || !bytes.Equal(data[:16], expected) {
		return errors.New("legacy VIP request mismatch")
	}
	remote, err := echoNetwork()
	if err != nil {
		return err
	}
	defer remote.Close()
	config := make([]byte, 0x30cc)
	copy(config, expected)
	binary.BigEndian.PutUint16(config[14:], 0x30bc)
	copy(config[16:], []byte{10, 253, 247, 221})
	binary.BigEndian.PutUint32(config[24:], 2)
	binary.BigEndian.PutUint32(config[36:], 1)
	binary.BigEndian.PutUint32(config[200:], 1)
	copy(config[204:], []byte{10, 253, 247, 222, 255, 255, 255, 255})
	if _, err = stream.Write(config); err != nil {
		return err
	}
	stream.SetDeadline(time.Time{})
	go func() {
		defer cancel()
		for {
			packet, e := remote.Receive(ctx)
			if e != nil || wire.WriteLegacy(stream, sid, 2, packet) != nil {
				return
			}
		}
	}()
	for {
		f, e := wire.ReadLegacy(stream)
		if e != nil {
			return e
		}
		if f.Session != sid {
			return errors.New("session mismatch")
		}
		switch f.Command {
		case 2:
			if e = remote.Inject(f.Payload); e != nil {
				return e
			}
		case 7:
			if e = wire.WriteLegacy(stream, sid, 7, nil); e != nil {
				return e
			}
		case 4:
			return nil
		default:
			return errors.New("unexpected command on legacy tunnel")
		}
	}
}
