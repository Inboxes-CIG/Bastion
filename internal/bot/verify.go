package bot

import (
	"context"
	"errors"
	"net"
	"strings"
	"sync"
	"time"
)

type Verification int

const (
	Unknown Verification = iota
	Verified
	Spoofed
)

func (v Verification) String() string {
	switch v {
	case Verified:
		return "verified"
	case Spoofed:
		return "spoofed"
	default:
		return "unknown"
	}
}

// Resolver is the subset of net.Resolver used for forward-confirmed rDNS.
type Resolver interface {
	LookupAddr(ctx context.Context, addr string) ([]string, error)
	LookupHost(ctx context.Context, host string) ([]string, error)
}

type verifyEntry struct {
	result Verification
	until  time.Time
}

type Verifier struct {
	resolver Resolver
	timeout  time.Duration
	ttl      time.Duration

	mu    sync.Mutex
	cache map[string]verifyEntry
}

func NewVerifier() *Verifier {
	return newVerifier(net.DefaultResolver, 2*time.Second, time.Hour)
}

func newVerifier(resolver Resolver, timeout, ttl time.Duration) *Verifier {
	return &Verifier{resolver: resolver, timeout: timeout, ttl: ttl, cache: map[string]verifyEntry{}}
}

// Verify performs a forward-confirmed reverse DNS check for bots that declare
// verification domains. DNS failures are fail-open (Unknown); a missing PTR,
// a PTR outside the allowed domains or a forward mismatch is Spoofed.
func (v *Verifier) Verify(ip string, b *Bot) Verification {
	if v == nil || v.resolver == nil || b == nil || len(b.VerifyDomains) == 0 {
		return Unknown
	}
	if net.ParseIP(strings.TrimSpace(ip)) == nil {
		return Unknown
	}
	key := strings.TrimSpace(ip) + "|" + b.ID
	now := time.Now()
	v.mu.Lock()
	if e, ok := v.cache[key]; ok && now.Before(e.until) {
		v.mu.Unlock()
		return e.result
	}
	v.mu.Unlock()

	res := v.lookup(ip, b)

	v.mu.Lock()
	v.cache[key] = verifyEntry{result: res, until: now.Add(v.ttl)}
	if len(v.cache) > 20000 {
		for k, e := range v.cache {
			if now.After(e.until) {
				delete(v.cache, k)
			}
		}
	}
	v.mu.Unlock()
	return res
}

func (v *Verifier) lookup(ip string, b *Bot) Verification {
	ctx, cancel := context.WithTimeout(context.Background(), v.timeout)
	defer cancel()

	names, err := v.resolver.LookupAddr(ctx, ip)
	if err != nil {
		var dnsErr *net.DNSError
		if errors.As(err, &dnsErr) && dnsErr.IsNotFound {
			return Spoofed
		}
		return Unknown
	}
	if len(names) == 0 {
		return Spoofed
	}

	matched := make([]string, 0, len(names))
	for _, name := range names {
		name = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(name), "."))
		if name == "" {
			continue
		}
		for _, domain := range b.VerifyDomains {
			domain = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(domain), "."))
			if name == domain || strings.HasSuffix(name, "."+domain) {
				matched = append(matched, name)
				break
			}
		}
	}
	if len(matched) == 0 {
		return Spoofed
	}

	want := net.ParseIP(ip)
	unknown := false
	for _, name := range matched {
		addrs, err := v.resolver.LookupHost(ctx, name)
		if err != nil {
			var dnsErr *net.DNSError
			if errors.As(err, &dnsErr) && dnsErr.IsNotFound {
				continue
			}
			unknown = true
			continue
		}
		for _, addr := range addrs {
			if got := net.ParseIP(strings.TrimSpace(addr)); got != nil && got.Equal(want) {
				return Verified
			}
		}
	}
	if unknown {
		return Unknown
	}
	return Spoofed
}
