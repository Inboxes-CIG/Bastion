package api

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func bindIssueRequest(t *testing.T, body string) error {
	t.Helper()
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/api/v1/certificates/issue", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	var req issueRequest
	return c.ShouldBindJSON(&req)
}

func TestIssueRequestEmailIsOptional(t *testing.T) {
	if err := bindIssueRequest(t, `{"site_id":"00000000-0000-0000-0000-000000000000"}`); err != nil {
		t.Fatalf("empty email should be accepted: %v", err)
	}
	if err := bindIssueRequest(t, `{"site_id":"00000000-0000-0000-0000-000000000000","email":""}`); err != nil {
		t.Fatalf("explicit empty email should be accepted: %v", err)
	}
}

func TestIssueRequestInvalidEmailIsRejected(t *testing.T) {
	if err := bindIssueRequest(t, `{"site_id":"00000000-0000-0000-0000-000000000000","email":"not-an-email"}`); err == nil {
		t.Fatal("invalid email should be rejected")
	}
}
