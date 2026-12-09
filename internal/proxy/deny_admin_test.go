package proxy

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// GUI requests from a denied admin origin must be dropped without any
// response body: status 444 is logged, the client sees a closed connection.
func TestDenyAdminGUIIsSilent(t *testing.T) {
	base := &noHijackWriter{}
	sw := &statusRecorder{ResponseWriter: base, status: http.StatusOK}
	r := httptest.NewRequest("GET", "/", nil)

	defer func() {
		if rec := recover(); rec != http.ErrAbortHandler {
			t.Fatalf("recover = %v, want http.ErrAbortHandler", rec)
		}
		if sw.status != statusSilentBlock {
			t.Fatalf("logged status = %d, want %d", sw.status, statusSilentBlock)
		}
		if base.status != 0 {
			t.Fatalf("response status = %d, want no response headers", base.status)
		}
	}()

	denyAdmin(sw, r)
	t.Fatal("denyAdmin returned instead of aborting")
}

// API clients keep a machine-readable 403 so tooling can surface the reason.
func TestDenyAdminAPIReturnsJSON403(t *testing.T) {
	rec := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/v1/sites", nil)
	denyAdmin(rec, r)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusForbidden)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("content type = %q, want JSON", ct)
	}
	if body := rec.Body.String(); !strings.Contains(body, "admin access denied") {
		t.Fatalf("body = %q", body)
	}
}
