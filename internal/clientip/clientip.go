// Package clientip resolves the real client address. Forwarding headers are
// only trusted when the direct peer is a configured trusted proxy (loopback is
// always trusted for local reverse proxies and the internal API hop).
package clientip

import (
	"fmt"
	"net"
	"net/http"
	"strings"
)

type Trusted struct {
	nets []*net.IPNet
}

func Parse(entries []string) (*Trusted, error) {
	t := &Trusted{}
	// Loopback is always trusted: local reverse proxies and the internal API
	// hop are not reachable by remote spoofers.
	for _, cidr := range []string{"127.0.0.0/8", "::1/128"} {
		_, n, _ := net.ParseCIDR(cidr)
		t.nets = append(t.nets, n)
	}
	for _, raw := range entries {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		if strings.Contains(raw, "/") {
			_, n, err := net.ParseCIDR(raw)
			if err != nil {
				return nil, fmt.Errorf("invalid trusted proxy %q: %w", raw, err)
			}
			t.nets = append(t.nets, n)
			continue
		}
		ip := parseIP(raw)
		if ip == nil {
			return nil, fmt.Errorf("invalid trusted proxy %q", raw)
		}
		bits := 128
		if v4 := ip.To4(); v4 != nil {
			ip = v4
			bits = 32
		}
		t.nets = append(t.nets, &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)})
	}
	return t, nil
}

func parseIP(s string) net.IP {
	s = strings.TrimSpace(s)
	if ip := net.ParseIP(s); ip != nil {
		return ip
	}
	if host, _, err := net.SplitHostPort(s); err == nil {
		return net.ParseIP(host)
	}
	s = strings.Trim(s, "[]")
	return net.ParseIP(s)
}

func (t *Trusted) Contains(ip net.IP) bool {
	if t == nil || ip == nil {
		return false
	}
	for _, n := range t.nets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

func (t *Trusted) IsTrusted(ipStr string) bool {
	return t.Contains(parseIP(ipStr))
}

// Peer returns the direct peer address without consulting headers.
func (t *Trusted) Peer(remoteAddr string) string {
	ip := parseIP(remoteAddr)
	if ip == nil {
		return strings.TrimSpace(remoteAddr)
	}
	return ip.String()
}

// Client returns the real client address. X-Forwarded-For is only considered
// when the direct peer is trusted; then the right-most untrusted hop wins, so
// client-supplied entries on the left cannot spoof the address.
func (t *Trusted) Client(remoteAddr string, h http.Header) string {
	peer := parseIP(remoteAddr)
	if peer == nil {
		return strings.TrimSpace(remoteAddr)
	}
	if !t.Contains(peer) {
		return peer.String()
	}

	if h != nil {
		if xff := strings.TrimSpace(h.Get("X-Forwarded-For")); xff != "" {
			parts := strings.Split(xff, ",")
			current := peer
			for i := len(parts) - 1; i >= 0; i-- {
				if !t.Contains(current) {
					break
				}
				ip := parseIP(parts[i])
				if ip == nil {
					continue
				}
				current = ip
			}
			return current.String()
		}
		if xr := parseIP(h.Get("X-Real-IP")); xr != nil {
			return xr.String()
		}
	}
	return peer.String()
}

// ClientFromRequest is a convenience wrapper.
func ClientFromRequest(r *http.Request, t *Trusted) string {
	if r == nil {
		return ""
	}
	return t.Client(r.RemoteAddr, r.Header)
}

// Client is the nil-safe package-level form of Trusted.Client.
func Client(remoteAddr string, h http.Header, t *Trusted) string {
	return t.Client(remoteAddr, h)
}
