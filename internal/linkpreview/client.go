package linkpreview

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"
)

// maxRedirects is how many redirects a link may take. Real pages need one
// or two (http to https, a short link).
const maxRedirects = 3

// ErrNotPublic means an address points into the home network or at the
// server itself. Fetching it would let anyone who can save a link look
// around the network of the NAS (server-side request forgery).
var ErrNotPublic = errors.New("address is not on the public internet")

// NewClient returns a client that only connects to public addresses. The
// address is checked when the connection is made, so redirects and DNS
// answers that change between lookups are checked too.
func NewClient(timeout time.Duration) *http.Client {
	dialer := &net.Dialer{Timeout: timeout, Control: publicOnly}
	return &http.Client{
		Timeout:       timeout,
		Transport:     &http.Transport{DialContext: dialer.DialContext, TLSHandshakeTimeout: timeout},
		CheckRedirect: limitRedirects,
	}
}

// publicOnly refuses a connection to an address that is not public.
func publicOnly(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return err
	}
	if !IsPublic(ip) {
		return fmt.Errorf("%s: %w", ip, ErrNotPublic)
	}
	return nil
}

// IsPublic reports whether an IP address is on the public internet: not
// loopback, private, link-local, multicast or the shared address space
// that carrier NAT and Tailscale use.
func IsPublic(ip netip.Addr) bool {
	ip = ip.Unmap()
	shared := netip.PrefixFrom(netip.AddrFrom4([4]byte{100, 64, 0, 0}), 10)
	return ip.IsGlobalUnicast() && !ip.IsPrivate() && !shared.Contains(ip)
}

// limitRedirects stops after a few redirects.
func limitRedirects(_ *http.Request, via []*http.Request) error {
	if len(via) > maxRedirects {
		return fmt.Errorf("more than %d redirects", maxRedirects)
	}
	return nil
}
