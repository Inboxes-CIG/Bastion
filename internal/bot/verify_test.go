package bot

import (
	"context"
	"errors"
	"net"
	"sync"
	"testing"
	"time"
)

type fakeResolver struct {
	mu      sync.Mutex
	ptrs    map[string][]string
	hosts   map[string][]string
	ptrErr  error
	hostErr error
	calls   int
}

func (f *fakeResolver) LookupAddr(ctx context.Context, addr string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.ptrErr != nil {
		return nil, f.ptrErr
	}
	return f.ptrs[addr], nil
}

func (f *fakeResolver) LookupHost(ctx context.Context, host string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.hostErr != nil {
		return nil, f.hostErr
	}
	return f.hosts[host], nil
}

func TestVerifyForwardConfirmed(t *testing.T) {
	ip := "203.0.113.10"
	f := &fakeResolver{
		ptrs:  map[string][]string{ip: {"crawl-203-0-113-10.googlebot.com."}},
		hosts: map[string][]string{"crawl-203-0-113-10.googlebot.com": {ip}},
	}
	v := newVerifier(f, time.Second, time.Hour)
	if got := v.Verify(ip, ByID("googlebot")); got != Verified {
		t.Fatalf("got %v, want verified", got)
	}
}

func TestVerifySpoofed(t *testing.T) {
	ip := "203.0.113.11"
	f := &fakeResolver{
		ptrs:  map[string][]string{ip: {"crawler.example.test."}},
		hosts: map[string][]string{},
	}
	v := newVerifier(f, time.Second, time.Hour)
	if got := v.Verify(ip, ByID("googlebot")); got != Spoofed {
		t.Fatalf("wrong PTR: got %v, want spoofed", got)
	}

	f = &fakeResolver{
		ptrs:  map[string][]string{ip: {"crawl.googlebot.com."}},
		hosts: map[string][]string{"crawl.googlebot.com": {"198.51.100.1"}},
	}
	v = newVerifier(f, time.Second, time.Hour)
	if got := v.Verify(ip, ByID("googlebot")); got != Spoofed {
		t.Fatalf("forward mismatch: got %v, want spoofed", got)
	}
}

func TestVerifyNotFoundAndErrors(t *testing.T) {
	ip := "203.0.113.12"
	f := &fakeResolver{ptrErr: &net.DNSError{Err: "no such host", Name: ip, IsNotFound: true}}
	v := newVerifier(f, time.Second, time.Hour)
	if got := v.Verify(ip, ByID("googlebot")); got != Spoofed {
		t.Fatalf("not found: got %v, want spoofed", got)
	}

	f = &fakeResolver{ptrErr: errors.New("temporary failure")}
	v = newVerifier(f, time.Second, time.Hour)
	if got := v.Verify(ip, ByID("googlebot")); got != Unknown {
		t.Fatalf("temporary error: got %v, want unknown", got)
	}
}

func TestVerifyCache(t *testing.T) {
	ip := "203.0.113.13"
	f := &fakeResolver{
		ptrs:  map[string][]string{ip: {"crawl.googlebot.com."}},
		hosts: map[string][]string{"crawl.googlebot.com": {ip}},
	}
	v := newVerifier(f, time.Second, time.Hour)
	if got := v.Verify(ip, ByID("googlebot")); got != Verified {
		t.Fatal("first verify failed")
	}
	before := f.calls
	if got := v.Verify(ip, ByID("googlebot")); got != Verified {
		t.Fatal("cached verify failed")
	}
	if f.calls != before {
		t.Fatalf("cache miss: calls %d -> %d", before, f.calls)
	}
}

func TestVerifyBotWithoutDomains(t *testing.T) {
	v := newVerifier(&fakeResolver{}, time.Second, time.Hour)
	if got := v.Verify("203.0.113.14", ByID("gptbot")); got != Unknown {
		t.Fatalf("got %v, want unknown", got)
	}
}
