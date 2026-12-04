package waf

import (
	"io"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestXSSMatches(t *testing.T) {
	cases := []string{
		`?q=<script>alert(1)</script>`,
		`?q=%3Cimg%20src=x%20onerror=alert(1)%3E`,
		`?next=javascript:alert(1)`,
		`?q=%26lt%3Bscript%26gt%3B`,
	}
	for _, raw := range cases {
		req := httptest.NewRequest("GET", "/search"+raw, nil)
		if m := InspectRequest(req, 4096); m.Category != "xss" {
			t.Fatalf("%s: match = %+v, want xss", raw, m)
		}
	}
}

func TestSQLiMatches(t *testing.T) {
	cases := []string{
		`?id=1%20UNION%20SELECT%20password%20FROM%20users`,
		`?id=1%27%20OR%201%3D1`,
		`?id=1;select%20sleep(5)`,
		`?q=information_schema.tables`,
		`?q=1%3B%20DROP%20TABLE%20users`,
	}
	for _, raw := range cases {
		req := httptest.NewRequest("GET", "/item"+raw, nil)
		if m := InspectRequest(req, 4096); m.Category != "sqli" {
			t.Fatalf("%s: match = %+v, want sqli", raw, m)
		}
	}
}

func TestLFIMatches(t *testing.T) {
	cases := []string{
		`?file=../../etc/passwd`,
		`?file=%2e%2e%2f%2e%2e%2fetc%2fpasswd`,
		`?file=php://filter/convert.base64-encode/resource=index.php`,
		`?file=/proc/self/environ`,
		`?file=C:%5Cwindows%5Cwin.ini`,
		`?file=test%00.php`,
	}
	for _, raw := range cases {
		req := httptest.NewRequest("GET", "/download"+raw, nil)
		if m := InspectRequest(req, 4096); m.Category != "lfi" {
			t.Fatalf("%s: match = %+v, want lfi", raw, m)
		}
	}
}

func TestBenignRequestsDoNotMatch(t *testing.T) {
	cases := []string{
		`?q=select+a+value+from+the+list`,
		`?q=hello+world`,
		`?q=%3Cb%3Ebold%3C%2Fb%3E`,
		`?path=/files/report.pdf`,
		`?q=two..dots`,
		`?url=https://example.com/docs`,
	}
	for _, raw := range cases {
		req := httptest.NewRequest("GET", "/search"+raw, nil)
		if m := InspectRequest(req, 4096); m.Rule != "" {
			t.Fatalf("%s: unexpected match %+v", raw, m)
		}
	}
}

func TestJSONBodyMatchesAndIsRestored(t *testing.T) {
	const body = `{"comment":"1 UNION SELECT password FROM users"}`
	req := httptest.NewRequest("POST", "/api/comments", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	m := InspectRequest(req, 4096)
	if m.Category != "sqli" {
		t.Fatalf("match = %+v, want sqli", m)
	}

	restored, err := io.ReadAll(req.Body)
	if err != nil {
		t.Fatal(err)
	}
	if string(restored) != body {
		t.Fatalf("restored body = %q, want %q", restored, body)
	}
}

func TestMultipartBodyIsSkipped(t *testing.T) {
	const body = `--x
Content-Disposition: form-data; name="comment"

<script>alert(1)</script>
--x--`
	req := httptest.NewRequest("POST", "/upload", strings.NewReader(body))
	req.Header.Set("Content-Type", "multipart/form-data; boundary=x")

	if m := InspectRequest(req, 4096); m.Rule != "" {
		t.Fatalf("multipart body should be skipped, got %+v", m)
	}
}
