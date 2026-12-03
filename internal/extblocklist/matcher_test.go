package extblocklist

import (
	"net/netip"
	"strings"
	"testing"
)

func TestParseAndMatch(t *testing.T) {
	m, err := ParseLines(strings.NewReader(`
# comment
203.0.113.5
192.0.2.0/24
2001:db8::/32
not-an-ip
`))
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]bool{
		"203.0.113.5":      true,
		"203.0.113.6":      false,
		"192.0.2.200":      true,
		"192.0.3.1":        false,
		"2001:db8::1":      true,
		"2001:db9::1":      false,
		"::ffff:192.0.2.1": true,
	}
	for raw, want := range cases {
		addr := netip.MustParseAddr(raw)
		if got := m.Match(addr); got != want {
			t.Fatalf("Match(%s) = %v, want %v", raw, got, want)
		}
	}
}

func TestMergeRanges(t *testing.T) {
	m, err := ParseLines(strings.NewReader(`
10.0.0.0/25
10.0.0.128/25
10.0.1.0/24
`))
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Count(); got != 1 {
		t.Fatalf("Count() = %d, want 1 merged range", got)
	}
	if !m.Match(netip.MustParseAddr("10.0.1.255")) {
		t.Fatal("expected merged range to match")
	}
}

func TestSnapshotRoundTrip(t *testing.T) {
	m, err := ParseLines(strings.NewReader("203.0.113.7\n198.51.100.0/24\n2001:db8::1\n"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := m.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	got, err := UnmarshalMatcher(b)
	if err != nil {
		t.Fatal(err)
	}
	if got.Count() != m.Count() {
		t.Fatalf("count = %d, want %d", got.Count(), m.Count())
	}
	if !got.Match(netip.MustParseAddr("198.51.100.42")) {
		t.Fatal("snapshot lost IPv4 range")
	}
	if !got.Match(netip.MustParseAddr("2001:db8::1")) {
		t.Fatal("snapshot lost IPv6 address")
	}
}
