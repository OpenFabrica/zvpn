package tunnel

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"zvpn/third_party/univpn/vpn"
)

type Report struct {
	Name, Pin              string
	NotBefore, NotAfter    time.Time
	Trusted, Compatibility bool
	Discovered, Separate   bool
}

func (r Report) ValidNow() bool {
	now := time.Now()
	return !now.Before(r.NotBefore) && !now.After(r.NotAfter)
}

func handshakeRejected(err error) bool {
	return err != nil && strings.Contains(err.Error(), "remote error: tls: handshake failure")
}

// Inspect sends FirstConnect only after TLS identity verification.
// A failed trust check may supply a certificate
// to display for independent verification. It is never used as a trust root.
func Inspect(ctx context.Context, gateway string, settings Settings) (Report, error) {
	opts := vpn.TLSOptions{Gateway: gateway, ServerName: settings.ServerName, PinSHA256: settings.Pin, Compatibility: settings.Compatibility}
	c, err := vpn.DialTLS(ctx, opts)
	if !opts.Compatibility && handshakeRejected(err) && ctx.Err() == nil {
		opts.Compatibility = true
		c, err = vpn.DialTLS(ctx, opts)
	}
	var leaf *x509.Certificate
	if err != nil {
		var cert *tls.CertificateVerificationError
		if !errors.As(err, &cert) || len(cert.UnverifiedCertificates) == 0 {
			if handshakeRejected(err) {
				return Report{}, errors.New("网关拒绝 TLS 握手，请与管理员确认网关类型和 TLS 配置")
			}
			return Report{}, loginError(err)
		}
		leaf = cert.UnverifiedCertificates[0]
	} else {
		defer c.Close()
		leaf = c.ConnectionState().PeerCertificates[0]
	}
	name := leaf.Subject.CommonName
	if name == "" && len(leaf.DNSNames) > 0 {
		name = leaf.DNSNames[0]
	}
	report := Report{Name: name, Pin: fmt.Sprintf("%x", sha256.Sum256(leaf.Raw)), NotBefore: leaf.NotBefore, NotAfter: leaf.NotAfter, Trusted: err == nil, Compatibility: opts.Compatibility}
	if report.Trusted {
		domain := settings.Domain
		if domain == "" {
			domain, _, _ = net.SplitHostPort(gateway)
		}
		stop := context.AfterFunc(ctx, func() { c.Close() })
		defer stop()
		report.Separate, err = vpn.Discover(c, domain)
		report.Discovered = err == nil
	}
	return report, nil
}
