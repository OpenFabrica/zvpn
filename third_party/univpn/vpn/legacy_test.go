package vpn

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"zvpn/third_party/univpn/wire"
)

func sampleReply() []byte {
	b := make([]byte, 56)
	binary.BigEndian.PutUint32(b, 0xf0f0f0f0)
	binary.BigEndian.PutUint32(b[44:], 1234)
	return b
}
func TestLegacyLoginEncoding(t *testing.T) {
	c, g := net.Pipe()
	defer c.Close()
	defer g.Close()
	c.SetDeadline(time.Now().Add(2 * time.Second))
	g.SetDeadline(time.Now().Add(2 * time.Second))
	req := Options{Domain: "vpn.example.org", Username: "user+&", Password: []byte(" &+%?#密\r\n")}
	done := make(chan error, 1)
	go func() { done <- sendLogin(c, req) }()
	parsed, err := http.ReadRequest(bufio.NewReader(g))
	if err != nil {
		t.Fatal("malformed request")
	}
	if err = <-done; err != nil {
		t.Fatal("write failed")
	}
	q := parsed.URL.Query()
	if q.Get("Password") != string(req.Password) || q.Get("UserName") != req.Username || parsed.Host != req.Domain || len(q) != 5 {
		t.Fatal("bad credential escaping")
	}
	req.Domain = "bad\r\nHost: other"
	if err = sendLogin(c, req); err == nil {
		t.Fatal("accepted header injection")
	}
	if v := macText(net.HardwareAddr{1, 2, 10, 15, 16, 255}); v != "0102-0A0F-10FF" {
		t.Fatal("bad MAC format")
	}
}

func TestLegacyReply(t *testing.T) {
	raw := sampleReply()
	for _, body := range [][]byte{raw, append([]byte("HTTP/1.1 200 OK\r\nContent-Length: 56\r\n\r\n"), raw...)} {
		sid, err := readLogin(io.MultiReader(bytes.NewReader(body[:3]), bytes.NewReader(body[3:])))
		if err != nil || sid != 1234 {
			t.Fatal("valid session not recognized", err)
		}
	}
	for _, size := range []int{0, 4, 7, 8, 18, 44, 48, 55} {
		if _, err := readLogin(bytes.NewReader(raw[:size])); err == nil {
			t.Fatalf("accepted truncation %d", size)
		}
	}
	for _, test := range []struct {
		offset int
		word   uint32
	}{
		{0, 0}, {4, 0xfffffffc}, {28, 1}, {44, 0}, {44, 0xffffffff}, {52, 1},
	} {
		bad := bytes.Clone(raw)
		binary.BigEndian.PutUint32(bad[test.offset:], test.word)
		sid, err := readLogin(bytes.NewReader(bad))
		if err == nil || sid != 0 {
			t.Fatal("accepted invalid response", test.offset)
		}
		if test.offset == 28 && !errors.Is(err, ErrEndpointComplianceRequired) {
			t.Fatal("endpoint policy was ignored")
		}
	}
	for _, bad := range []string{"HTTP/1.1 302 Found\r\nLocation: https://localhost/private\r\n\r\n", "HTTP/private", "<html>private</html>"} {
		_, err := readLogin(strings.NewReader(bad))
		if err == nil || strings.Contains(err.Error(), "private") {
			t.Fatal("server-supplied text leaked")
		}
	}
}

func TestLegacyAssignment(t *testing.T) {
	p := make([]byte, 188+24)
	copy(p, []byte{10, 23, 5, 1})
	binary.BigEndian.PutUint32(p[8:], 2)
	binary.BigEndian.PutUint32(p[184:], 2)
	copy(p[188:], []byte{10, 5, 1, 9, 255, 255, 255, 0})
	copy(p[200:], []byte{172, 18, 9, 7, 255, 255, 255, 255})
	var s Session
	if err := s.legacyAssignment(p); err != nil || s.VIP.String() != "10.23.5.1" || len(s.Routes) != 2 || s.Routes[0].String() != "10.5.1.0/24" || s.Routes[1].String() != "172.18.9.7/32" {
		t.Fatal(s.Routes, err)
	}
	for _, offset := range []int{8, 184, 193, 199} {
		invalid := bytes.Clone(p)
		invalid[offset] = 42
		if err := s.legacyAssignment(invalid); err == nil {
			t.Fatal("bad config accepted", offset)
		}
	}
	if err := s.legacyAssignment(p[:len(p)-1]); err == nil {
		t.Fatal("truncated route list accepted")
	}
}

func TestLegacyAuthFailureNoRetryOrTunnel(t *testing.T) {
	for _, scenario := range []string{"denied", "policy", "new certificate"} {
		t.Run(scenario, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
			defer cancel()
			c, g := net.Pipe()
			defer g.Close()
			badTLS := errors.New("gateway pin changed")
			count := 0
			dial := func(context.Context) (net.Conn, error) {
				count++
				if count > 1 {
					return nil, badTLS
				}
				return c, nil
			}
			finished := make(chan error, 1)
			go func() {
				if _, e := http.ReadRequest(bufio.NewReader(g)); e != nil {
					finished <- e
					return
				}
				reply := sampleReply()
				if scenario == "denied" {
					reply[4] = 255
				}
				if scenario == "policy" {
					reply[31] = 1
				}
				_, e := g.Write(reply)
				finished <- e
			}()
			s, err := legacyLogin(ctx, Options{Username: "sample", Password: []byte("sample-only"), Domain: "vpn.example.org"}, dial)
			if err == nil || s != nil || strings.Contains(err.Error(), "sample") {
				t.Fatal("unexpected authorization or exposed credentials")
			}
			if scenario == "new certificate" {
				if count != 2 || !errors.Is(err, badTLS) {
					t.Fatal("missing tunnel certificate validation", count, err)
				}
			} else if count != 1 {
				t.Fatal("second connection after denial")
			}
			if e := <-finished; e != nil {
				t.Fatal(e)
			}
		})
	}
}

func TestLegacyTunnelLifecycle(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	client, peer := net.Pipe()
	defer peer.Close()
	s := &Session{control: client, legacyID: 35, started: time.Now()}
	done := make(chan error, 1)
	go func() {
		done <- s.Run(ctx, func([]byte) error { return fmt.Errorf("unexpected data") }, func(c context.Context) ([]byte, error) { <-c.Done(); return nil, c.Err() })
	}()
	peer.SetDeadline(time.Now().Add(2 * time.Second))
	if err := wire.WriteLegacy(peer, 35, wire.LegacyAlive, nil); err != nil {
		t.Fatal(err)
	}
	if err := wire.WriteLegacy(peer, 35, wire.LegacyRevoked, nil); err != nil {
		t.Fatal(err)
	}
	f, err := wire.ReadLegacy(peer)
	if err != nil || f.Command != wire.LegacyQuit {
		t.Fatal("missing disconnect", err)
	}
	if e := <-done; !errors.Is(e, ErrSessionRevoked) || s.legacyID != 0 {
		t.Fatal("revocation not handled", e)
	}
}

func TestLegacyIdleHeartbeats(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		client, peer := net.Pipe()
		defer peer.Close()
		s := Session{control: client, legacyID: 20, started: time.Now()}
		done := make(chan error, 1)
		go func() {
			done <- s.Run(ctx, func([]byte) error { return errors.New("unexpected data") }, func(c context.Context) ([]byte, error) { <-c.Done(); return nil, c.Err() })
		}()
		for range 8 {
			peer.SetDeadline(time.Now().Add(11 * time.Second))
			f, e := wire.ReadLegacy(peer)
			if e != nil || f.Command != wire.LegacyAlive || f.Session != 20 || len(f.Payload) != 0 {
				t.Fatal("bad heartbeat", e)
			}
			if err := wire.WriteLegacy(peer, 20, wire.LegacyAlive, nil); err != nil {
				t.Fatal(err)
			}
		}
		if time.Since(s.started) != 80*time.Second {
			t.Fatal("unexpected heartbeat interval")
		}
		synctest.Wait()
		cancel()
		f, e := wire.ReadLegacy(peer)
		if e != nil || f.Command != wire.LegacyQuit {
			t.Fatal("missing disconnect after idle", e)
		}
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	})
}
