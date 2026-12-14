package app

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"time"
)

// The pin lives with the credentials for one root, outside the library and queue.
type nasCredential struct {
	Folder, Username, Password string
	Fingerprint                string `json:",omitempty"`
}

type NASCertificateError struct{ Fingerprint string }

func (*NASCertificateError) Error() string { return "NAS: verify the server certificate fingerprint" }

func nasFingerprint(cert *x509.Certificate) string {
	return fmt.Sprintf("%X", sha256.Sum256(cert.Raw))
}

func privateNAS(root *url.URL) bool {
	ip, err := netip.ParseAddr(root.Hostname())
	return err == nil && ip.Zone() == "" && ip.IsPrivate()
}

func validNASOrigin(root *url.URL, fingerprint string) bool {
	switch root.Scheme {
	case "http":
		return fingerprint == "" && privateNAS(root)
	case "https":
		return fingerprint == "" || privateNAS(root)
	default:
		return false
	}
}

// Keep LAN credentials off environment proxies. Each pinned transport is
// scoped to one client, so a connection cannot be reused across pins.
func nasDirectTransport(pin string) *http.Transport {
	transport := &http.Transport{
		IdleConnTimeout:     15 * time.Second,
		TLSHandshakeTimeout: 10 * time.Second,
		DialContext:         (&net.Dialer{Timeout: 10 * time.Second}).DialContext,
	}
	if pin != "" {
		transport.TLSClientConfig = &tls.Config{
			InsecureSkipVerify: true, // Exact leaf pin replaces CA and hostname verification on private IPs.
			VerifyConnection: func(state tls.ConnectionState) error {
				if len(state.PeerCertificates) == 0 || nasFingerprint(state.PeerCertificates[0]) != pin {
					return errors.New("NAS: certificate changed")
				}
				return nil
			},
		}
	}
	return transport
}
