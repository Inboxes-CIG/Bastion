package corazaengine

import (
	"io"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCorazaSQLiAndBodyRestore(t *testing.T) {
	e, err := New(Config{ParanoiaLevel: 1, AnomalyThreshold: 5, RequestBodyLimitKB: 128, DataDir: t.TempDir()})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if !e.Ready() {
		t.Fatal("engine not ready")
	}

	// URL SQLi: audit instance reports matches, block instance interrupts.
	req := httptest.NewRequest("GET", "http://example.com/?id=1%27%20OR%201=1--", nil)
	audit := e.Process(req, "203.0.113.1", false)
	if len(audit.Matches) == 0 {
		t.Fatal("audit: no CRS matches for SQLi")
	}
	if audit.Interrupted {
		t.Fatal("audit instance must not interrupt")
	}
	block := e.Process(req, "203.0.113.1", true)
	if !block.Interrupted {
		t.Fatalf("block: expected interruption, matches=%v", block.Matches)
	}

	// Benign request must pass.
	req2 := httptest.NewRequest("GET", "http://example.com/?q=hello", nil)
	if res := e.Process(req2, "203.0.113.1", true); res.Interrupted {
		t.Fatalf("benign request blocked: %v", res.Matches)
	}

	// POST body is inspected and restored for the upstream.
	const body = `{"comment":"1 UNION SELECT password FROM users"}`
	req3 := httptest.NewRequest("POST", "http://example.com/api/comments", strings.NewReader(body))
	req3.Header.Set("Content-Type", "application/json")
	res := e.Process(req3, "203.0.113.1", false)
	if len(res.Matches) == 0 {
		t.Fatal("audit: no CRS matches for JSON body SQLi")
	}
	got, err := io.ReadAll(req3.Body)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != body {
		t.Fatalf("body not restored: %q", got)
	}
}
