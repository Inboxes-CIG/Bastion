package extblocklist

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"net/netip"
	"sort"
	"strings"
)

type range4 struct {
	start uint32
	end   uint32
}

type range6 struct {
	start [16]byte
	end   [16]byte
}

// Matcher is an immutable, compact set of IPv4/IPv6 ranges. It is safe for
// concurrent reads after construction.
type Matcher struct {
	v4 []range4
	v6 []range6
}

// ParseLines parses one IP or CIDR per line. Blank lines and comments starting
// with #, ; or // are ignored; trailing whitespace/comments are trimmed.
func ParseLines(r io.Reader) (*Matcher, error) {
	if r == nil {
		return &Matcher{}, nil
	}
	var v4 []range4
	var v6 []range6
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "//") {
			continue
		}
		if i := strings.IndexAny(line, " \t#;"); i >= 0 {
			line = strings.TrimSpace(line[:i])
		}
		if line == "" {
			continue
		}
		if strings.Contains(line, "/") {
			p, err := netip.ParsePrefix(line)
			if err != nil {
				continue
			}
			addPrefix(&v4, &v6, p)
			continue
		}
		addr, err := netip.ParseAddr(line)
		if err != nil {
			continue
		}
		addr = addr.Unmap()
		if addr.Is4() {
			x := ip4ToUint32(addr)
			v4 = append(v4, range4{start: x, end: x})
		} else if addr.Is6() {
			var x [16]byte
			x = addr.As16()
			v6 = append(v6, range6{start: x, end: x})
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return &Matcher{v4: merge4(v4), v6: merge6(v6)}, nil
}

func addPrefix(v4 *[]range4, v6 *[]range6, p netip.Prefix) {
	p = p.Masked()
	addr := p.Addr().Unmap()
	if addr.Is4() {
		start := ip4ToUint32(addr)
		hostBits := 32 - p.Bits()
		var end uint32
		if hostBits <= 0 {
			end = start
		} else if hostBits >= 32 {
			end = math.MaxUint32
		} else {
			end = start | uint32((uint64(1)<<hostBits)-1)
		}
		*v4 = append(*v4, range4{start: start, end: end})
		return
	}
	if !addr.Is6() {
		return
	}
	start := addr.As16()
	end := start
	for bit := p.Bits(); bit < 128; bit++ {
		end[bit/8] |= 1 << (7 - uint(bit%8))
	}
	*v6 = append(*v6, range6{start: start, end: end})
}

func ip4ToUint32(a netip.Addr) uint32 {
	b := a.As4()
	return uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])
}

func merge4(in []range4) []range4 {
	if len(in) == 0 {
		return nil
	}
	sort.Slice(in, func(i, j int) bool {
		if in[i].start == in[j].start {
			return in[i].end < in[j].end
		}
		return in[i].start < in[j].start
	})
	out := in[:0]
	for _, r := range in {
		if len(out) == 0 {
			out = append(out, r)
			continue
		}
		last := &out[len(out)-1]
		touches := r.start <= last.end
		if !touches && last.end != math.MaxUint32 {
			touches = r.start == last.end+1
		}
		if touches {
			if r.end > last.end {
				last.end = r.end
			}
			continue
		}
		out = append(out, r)
	}
	return out
}

func merge6(in []range6) []range6 {
	if len(in) == 0 {
		return nil
	}
	sort.Slice(in, func(i, j int) bool {
		return bytes.Compare(in[i].start[:], in[j].start[:]) < 0
	})
	out := in[:0]
	for _, r := range in {
		if len(out) == 0 {
			out = append(out, r)
			continue
		}
		last := &out[len(out)-1]
		if bytes.Compare(r.start[:], last.end[:]) <= 0 || next16(last.end) == r.start {
			if bytes.Compare(r.end[:], last.end[:]) > 0 {
				last.end = r.end
			}
			continue
		}
		out = append(out, r)
	}
	return out
}

func next16(a [16]byte) [16]byte {
	for i := 15; i >= 0; i-- {
		a[i]++
		if a[i] != 0 {
			break
		}
	}
	return a
}

// Match reports whether addr is inside one of the ranges.
func (m *Matcher) Match(addr netip.Addr) bool {
	if m == nil {
		return false
	}
	addr = addr.Unmap()
	if addr.Is4() {
		x := ip4ToUint32(addr)
		i := sort.Search(len(m.v4), func(i int) bool { return m.v4[i].end >= x })
		return i < len(m.v4) && m.v4[i].start <= x
	}
	if !addr.Is6() {
		return false
	}
	x := addr.As16()
	i := sort.Search(len(m.v6), func(i int) bool { return bytes.Compare(m.v6[i].end[:], x[:]) >= 0 })
	return i < len(m.v6) && bytes.Compare(m.v6[i].start[:], x[:]) <= 0
}

// Count returns the number of merged ranges.
func (m *Matcher) Count() int {
	if m == nil {
		return 0
	}
	return len(m.v4) + len(m.v6)
}

const snapshotMagic = "EBL1"

// MarshalBinary stores the matcher in a compact binary snapshot.
func (m *Matcher) MarshalBinary() ([]byte, error) {
	if m == nil {
		return []byte(snapshotMagic), nil
	}
	if len(m.v4) > math.MaxUint32 || len(m.v6) > math.MaxUint32 {
		return nil, fmt.Errorf("too many ranges")
	}
	size := 12 + len(m.v4)*8 + len(m.v6)*32
	b := make([]byte, size)
	copy(b[:4], snapshotMagic)
	binary.BigEndian.PutUint32(b[4:8], uint32(len(m.v4)))
	binary.BigEndian.PutUint32(b[8:12], uint32(len(m.v6)))
	off := 12
	for _, r := range m.v4 {
		binary.BigEndian.PutUint32(b[off:off+4], r.start)
		binary.BigEndian.PutUint32(b[off+4:off+8], r.end)
		off += 8
	}
	for _, r := range m.v6 {
		copy(b[off:off+16], r.start[:])
		copy(b[off+16:off+32], r.end[:])
		off += 32
	}
	return b, nil
}

// UnmarshalMatcher loads a snapshot produced by MarshalBinary.
func UnmarshalMatcher(b []byte) (*Matcher, error) {
	if len(b) < 12 || string(b[:4]) != snapshotMagic {
		return nil, fmt.Errorf("invalid blocklist snapshot")
	}
	n4 := int(binary.BigEndian.Uint32(b[4:8]))
	n6 := int(binary.BigEndian.Uint32(b[8:12]))
	if n4 < 0 || n6 < 0 || n4 > 20_000_000 || n6 > 5_000_000 {
		return nil, fmt.Errorf("invalid blocklist snapshot size")
	}
	want := 12 + n4*8 + n6*32
	if len(b) != want {
		return nil, fmt.Errorf("truncated blocklist snapshot")
	}
	m := &Matcher{v4: make([]range4, n4), v6: make([]range6, n6)}
	off := 12
	for i := 0; i < n4; i++ {
		m.v4[i].start = binary.BigEndian.Uint32(b[off : off+4])
		m.v4[i].end = binary.BigEndian.Uint32(b[off+4 : off+8])
		off += 8
	}
	for i := 0; i < n6; i++ {
		copy(m.v6[i].start[:], b[off:off+16])
		copy(m.v6[i].end[:], b[off+16:off+32])
		off += 32
	}
	return m, nil
}
