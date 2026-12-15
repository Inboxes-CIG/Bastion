package corazaengine

import (
	"io"
	"net/http/httptest"
	"os"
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

func TestCorazaCustomRulesAndDisabledIDs(t *testing.T) {
	cfg := Config{
		ParanoiaLevel:      1,
		AnomalyThreshold:   5,
		RequestBodyLimitKB: 128,
		CustomRules:        `SecRule ARGS:customtest "@contains evil" "id:1000101,phase:2,deny,status:403,msg:'Custom evil blocked'"`,
		DataDir:            t.TempDir(),
	}
	e, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	block := e.Process(httptest.NewRequest("GET", "http://example.com/?customtest=evil", nil), "203.0.113.1", true)
	if !block.Interrupted {
		t.Fatal("custom rule must block in block mode")
	}
	found := false
	for _, m := range block.Matches {
		if m.RuleID == "1000101" && strings.Contains(m.Message, "Custom evil blocked") {
			found = true
		}
		if m.RuleID == "980170" {
			t.Fatalf("CRS meta rule must stay filtered from matches: %+v", m)
		}
	}
	if !found {
		t.Fatalf("custom rule match missing: %+v", block.Matches)
	}

	audit := e.Process(httptest.NewRequest("GET", "http://example.com/?customtest=evil", nil), "203.0.113.1", false)
	if audit.Interrupted {
		t.Fatal("audit instance must not interrupt custom rule")
	}
	if len(audit.Matches) == 0 || audit.Matches[len(audit.Matches)-1].RuleID != "1000101" {
		t.Fatalf("audit custom rule match missing: %+v", audit.Matches)
	}

	cfg.DisabledRuleIDs = "1000101"
	e2, err := New(cfg)
	if err != nil {
		t.Fatalf("New with disabled id: %v", err)
	}
	res := e2.Process(httptest.NewRequest("GET", "http://example.com/?customtest=evil", nil), "203.0.113.1", true)
	if res.Interrupted {
		t.Fatalf("disabled custom rule must not block: %+v", res.Matches)
	}
}

func TestCorazaDisabledCRSRules(t *testing.T) {
	cfg := Config{ParanoiaLevel: 1, AnomalyThreshold: 5, RequestBodyLimitKB: 128, DataDir: t.TempDir()}
	e, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	target := "http://example.com/?id=1%27%20OR%201=1--"
	audit := e.Process(httptest.NewRequest("GET", target, nil), "203.0.113.1", false)
	if len(audit.Matches) == 0 {
		t.Fatal("audit: no CRS matches for SQLi")
	}
	ids := make([]string, 0, len(audit.Matches))
	seen := map[string]bool{}
	for _, m := range audit.Matches {
		if m.RuleID == "980170" || m.RuleID == "980044" || m.RuleID == "980099" {
			t.Fatalf("CRS meta rule must stay filtered from matches: %+v", m)
		}
		if !seen[m.RuleID] {
			seen[m.RuleID] = true
			ids = append(ids, m.RuleID)
		}
	}
	cfg.DisabledRuleIDs = strings.Join(ids, " ")
	e2, err := New(cfg)
	if err != nil {
		t.Fatalf("New with disabled CRS ids: %v", err)
	}
	res := e2.Process(httptest.NewRequest("GET", target, nil), "203.0.113.1", true)
	if res.Interrupted || len(res.Matches) != 0 {
		t.Fatalf("CRS matches must disappear when all matched rule IDs are disabled: interrupted=%v matches=%+v", res.Interrupted, res.Matches)
	}
}

func TestCorazaValidate(t *testing.T) {
	dir := t.TempDir()
	if err := Validate(Config{DataDir: dir, DisabledRuleIDs: "942100, 942200-942299"}); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
	if err := Validate(Config{DataDir: dir, CustomRules: `SecRule ARGS:foo "@contains bar" "id:1000101,phase:2,deny,status:403,msg:'ok'"`}); err != nil {
		t.Fatalf("valid custom rule rejected: %v", err)
	}
	if err := Validate(Config{DataDir: dir, CustomRules: "NotADirective foo"}); err == nil {
		t.Fatal("invalid directive accepted")
	}
	for _, bad := range []string{"abc", "942100-", "10-5", "0", "-942100", "1-2-3"} {
		if err := Validate(Config{DataDir: dir, DisabledRuleIDs: bad}); err == nil {
			t.Fatalf("invalid rule id %q accepted", bad)
		}
	}
}

func TestCorazaUpdateKeepsLastValidRules(t *testing.T) {
	dir := t.TempDir()
	base := Config{ParanoiaLevel: 1, AnomalyThreshold: 5, RequestBodyLimitKB: 128, DataDir: dir}
	e, err := New(base)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	req := func() bool {
		return e.Process(httptest.NewRequest("GET", "http://example.com/?customtest=evil", nil), "203.0.113.1", true).Interrupted
	}
	if req() {
		t.Fatal("benign request blocked before custom rule")
	}
	withRule := base
	withRule.CustomRules = `SecRule ARGS:customtest "@contains evil" "id:1000101,phase:2,deny,status:403,msg:'Custom evil blocked'"`
	if err := e.Update(withRule); err != nil {
		t.Fatalf("Update custom rule: %v", err)
	}
	if !req() {
		t.Fatal("custom rule not active after Update")
	}
	bad := withRule
	bad.CustomRules = "NotADirective foo"
	if err := e.Update(bad); err == nil {
		t.Fatal("invalid update accepted")
	}
	if !req() {
		t.Fatal("failed update must keep last valid rules active")
	}
	disabled := withRule
	disabled.DisabledRuleIDs = "1000101"
	if err := e.Update(disabled); err != nil {
		t.Fatalf("Update disabled rule id: %v", err)
	}
	if req() {
		t.Fatal("custom rule still active after disabling its ID")
	}
}

func TestCorazaMaxBodyLimitValidates(t *testing.T) {
	if err := Validate(Config{DataDir: t.TempDir(), RequestBodyLimitKB: 1048576}); err != nil {
		t.Fatalf("1 GiB body limit rejected: %v", err)
	}
}

func TestRecordingBodySpoolsAndRestores(t *testing.T) {
	dir := t.TempDir()
	body := strings.Repeat("x", 2*1024*1024+123)
	rec := &recordingBody{r: io.NopCloser(strings.NewReader(body)), dir: dir}
	prefix := make([]byte, 1536*1024)
	if _, err := io.ReadFull(rec, prefix); err != nil {
		t.Fatalf("read recorded prefix: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read spool dir: %v", err)
	}
	spooled := false
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "bastion-body-") {
			spooled = true
		}
	}
	if !spooled {
		t.Fatal("expected large body to be spooled to disk")
	}
	replay := rec.replay()
	got, err := io.ReadAll(replay)
	if err != nil {
		t.Fatalf("read replayed body: %v", err)
	}
	if string(got) != body {
		t.Fatalf("body not restored: got %d bytes, want %d", len(got), len(body))
	}
	if err := replay.Close(); err != nil {
		t.Fatalf("close replay body: %v", err)
	}
	entries, err = os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read spool dir after close: %v", err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "bastion-body-") {
			t.Fatalf("spool file left behind: %s", entry.Name())
		}
	}
}
