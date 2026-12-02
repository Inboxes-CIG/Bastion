package proxy

import (
	"net/http/httptest"
	"testing"
)

func TestLoggedRequestURIIncludesQuery(t *testing.T) {
	req := httptest.NewRequest("GET", "/search?q=hello&page=2", nil)
	if got := loggedRequestURI(req); got != "/search?q=hello&page=2" {
		t.Fatalf("loggedRequestURI = %q", got)
	}
}
