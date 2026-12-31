package tunnel

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"zvpn/third_party/univpn/vpn"
)

func TestLegacyGateway(t *testing.T) {
	var received atomic.Int32
	legacy := httptest.NewUnstartedServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { received.Add(1) }))
	legacy.TLS = &tls.Config{MinVersion: tls.VersionTLS12, MaxVersion: tls.VersionTLS12, CipherSuites: []uint16{tls.TLS_RSA_WITH_AES_128_CBC_SHA256}}
	legacy.Config.ErrorLog = log.New(io.Discard, "", 0)
	legacy.StartTLS()
	defer legacy.Close()
	gateway := legacy.Listener.Addr().String()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	req := Request{Gateway: gateway}
	if conn, err := vpn.DialTLS(ctx, req.tlsOptions()); conn != nil || err == nil || !strings.Contains(loginError(err).Error(), "TLS 握手") {
		t.Fatalf("expected handshake rejection before compatibility selected: %v", err)
	}
	report, err := Inspect(ctx, gateway, req.Settings)
	if err != nil {
		t.Fatal(err)
	}
	expected := fmt.Sprintf("%x", sha256.Sum256(legacy.Certificate().Raw))
	if !report.Compatibility || report.Trusted || !report.ValidNow() || report.Pin != expected {
		t.Fatalf("unexpected report: %+v", report)
	}
	req.Compatibility = true
	if req.ValidateSettings() == nil {
		t.Fatal("compatibility should require a pin")
	}
	req.Pin = strings.Repeat("a", 64)
	if _, err = Inspect(ctx, gateway, req.Settings); err == nil || !strings.Contains(err.Error(), "不一致") {
		t.Fatal("pin change should fail", err)
	}
	req.Pin = expected
	if err = req.ValidateSettings(); err != nil {
		t.Fatal(err)
	}
	conn, err := vpn.DialTLS(ctx, req.tlsOptions())
	if err != nil {
		t.Fatal("trusted gateway rejected", err)
	}
	conn.Close()
	if received.Load() != 0 {
		t.Fatal("sent application data")
	}
}

func TestInspectionNoDowngrade(t *testing.T) {
	srv := httptest.NewTLSServer(http.NotFoundHandler())
	defer srv.Close()
	srv.Config.ErrorLog = log.New(io.Discard, "", 0)
	r, err := Inspect(t.Context(), srv.Listener.Addr().String(), Settings{})
	if err != nil || r.Compatibility || r.Trusted || r.Pin == "" {
		t.Fatalf("unexpected report %+v %v", r, err)
	}
}

func TestInspectSiteDiscovery(t *testing.T) {
	l, pin := gateway(t, "127.0.0.1:0")
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		c, err := l.Accept()
		if err != nil {
			done <- err
			return
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(3 * time.Second))
		if _, err = io.ReadFull(c, make([]byte, 340)); err != nil {
			done <- err
			return
		}
		b := make([]byte, 536)
		copy(b, []byte{0xfe, 0xfc, 0xef, 0xbe, 0xc1, 0x92, 0xa4, 0xd6, 0xff, 0xff, 0xff, 0xff, 0, 0x1d, 2, 8})
		if _, err = c.Write(b); err != nil {
			done <- err
			return
		}
		if n, e := c.Read(make([]byte, 1)); n != 0 || e != io.EOF {
			done <- fmt.Errorf("unexpected data after discovery: %d %v", n, e)
			return
		}
		done <- nil
	}()
	report, err := Inspect(ctx, l.Addr().String(), Settings{Pin: pin})
	if err != nil || !report.Trusted || !report.Discovered || !report.Separate {
		t.Fatal(report, err)
	}
	if err = <-done; err != nil {
		t.Fatal(err)
	}
}
