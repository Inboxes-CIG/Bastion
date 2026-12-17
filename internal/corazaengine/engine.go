// Package corazaengine embeds Coraza v3 with the OWASP Core Rule Set as an
// alternative WAF engine. It exposes a small request-processing API for the
// proxy and keeps separate audit (DetectionOnly) and blocking instances so a
// site can be switched between audit and block mode without rebuilding.
package corazaengine

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"

	corazaconf "github.com/corazawaf/coraza-coreruleset/coraza/v3"
	"github.com/corazawaf/coraza-coreruleset/crs/v4"
	"github.com/corazawaf/coraza/v3"
	"github.com/corazawaf/coraza/v3/types"
	"github.com/inboxes-cig/bastion/internal/settings"
	"github.com/jcchavezs/mergefs"
)

const (
	CorazaVersion  = "3.8.2"
	CRSVersion     = "4.31.0"
	DefaultDataDir = "/var/lib/bastion/coraza"
)

type Config struct {
	ParanoiaLevel      int
	AnomalyThreshold   int
	RequestBodyLimitKB int
	DisabledRuleIDs    string
	CustomRules        string
	DataDir            string
}

func ConfigFromSettings(w settings.WAFConfig) Config {
	return Config{
		ParanoiaLevel:      w.ParanoiaLevel,
		AnomalyThreshold:   w.AnomalyThreshold,
		RequestBodyLimitKB: w.RequestBodyLimitKB,
		DisabledRuleIDs:    w.DisabledRuleIDs,
		CustomRules:        w.CustomRules,
		DataDir:            DefaultDataDir,
	}
}

func (c Config) normalize() Config {
	if c.ParanoiaLevel < 1 || c.ParanoiaLevel > 4 {
		c.ParanoiaLevel = 1
	}
	if c.AnomalyThreshold < 1 || c.AnomalyThreshold > 100 {
		c.AnomalyThreshold = 5
	}
	if c.RequestBodyLimitKB < 1 || c.RequestBodyLimitKB > settings.MaxRequestBodyLimitKB {
		c.RequestBodyLimitKB = settings.DefaultRequestBodyLimitKB
	}
	c.DisabledRuleIDs = strings.TrimSpace(c.DisabledRuleIDs)
	c.CustomRules = strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(c.CustomRules, "\r\n", "\n"), "\r", "\n"))
	if strings.TrimSpace(c.DataDir) == "" {
		c.DataDir = DefaultDataDir
	}
	return c
}

// Validate builds the blocking Coraza instance with the given configuration
// so callers can reject invalid custom rules before persisting them.
func Validate(cfg Config) error {
	_, err := buildWAF(cfg.normalize(), true)
	return err
}

func normalizeDisabledRuleIDs(input string) ([]string, error) {
	cleaned := strings.NewReplacer(",", " ", ";", " ", "\n", " ", "\t", " ").Replace(input)
	fields := strings.Fields(cleaned)
	if len(fields) == 0 {
		return nil, nil
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(fields))
	for _, token := range fields {
		if token == "" {
			continue
		}
		parts := strings.Split(token, "-")
		if len(parts) > 2 {
			return nil, fmt.Errorf("invalid rule id %q", token)
		}
		start, err := strconv.Atoi(parts[0])
		if err != nil || start <= 0 || start > 1000000000 {
			return nil, fmt.Errorf("invalid rule id %q (expected a positive number or range like 942100-942199)", token)
		}
		normalized := strconv.Itoa(start)
		if len(parts) == 2 {
			end, err := strconv.Atoi(parts[1])
			if err != nil || end <= 0 || end > 1000000000 || end < start {
				return nil, fmt.Errorf("invalid rule id range %q", token)
			}
			normalized += "-" + strconv.Itoa(end)
		}
		if !seen[normalized] {
			seen[normalized] = true
			out = append(out, normalized)
		}
	}
	return out, nil
}

type Match struct {
	RuleID   string
	Message  string
	Data     string
	Severity string
	Tags     string
	Phase    string
}

type Result struct {
	Interrupted   bool
	Action        string
	Status        int
	TransactionID string
	Matches       []Match
}

type Engine struct {
	mu      sync.RWMutex
	audit   coraza.WAF
	block   coraza.WAF
	cfg     Config
	lastErr error
}

// New builds the audit and blocking Coraza instances with CRS. Both are built
// up front so a broken ruleset/setup fails at startup instead of on the first
// request.
func New(cfg Config) (*Engine, error) {
	cfg = cfg.normalize()
	audit, err := buildWAF(cfg, false)
	if err != nil {
		return nil, err
	}
	block, err := buildWAF(cfg, true)
	if err != nil {
		return nil, err
	}
	return &Engine{audit: audit, block: block, cfg: cfg}, nil
}

func (e *Engine) Update(cfg Config) error {
	if e == nil {
		return nil
	}
	cfg = cfg.normalize()
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.cfg == cfg && e.audit != nil && e.block != nil {
		return nil
	}
	audit, err := buildWAF(cfg, false)
	if err != nil {
		e.lastErr = err
		return err
	}
	block, err := buildWAF(cfg, true)
	if err != nil {
		e.lastErr = err
		return err
	}
	e.audit, e.block, e.cfg, e.lastErr = audit, block, cfg, nil
	return nil
}

func (e *Engine) Ready() bool {
	if e == nil {
		return false
	}
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.audit != nil && e.block != nil
}

func (e *Engine) LastError() string {
	if e == nil {
		return ""
	}
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.lastErr == nil {
		return ""
	}
	return e.lastErr.Error()
}

func ensureWritableTempDir(preferred string) error {
	// Coraza's default temp directory is os.TempDir(). Under systemd
	// ProtectSystem=strict /tmp is read-only, so fall back to the Coraza data
	// directory and point TMPDIR there before building the WAF.
	if f, err := os.CreateTemp("", "coraza"); err == nil {
		name := f.Name()
		_ = f.Close()
		_ = os.Remove(name)
		return nil
	}
	if err := os.MkdirAll(preferred, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(preferred, "coraza")
	if err != nil {
		return err
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return os.Setenv("TMPDIR", preferred)
}

func buildWAF(cfg Config, block bool) (coraza.WAF, error) {
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return nil, fmt.Errorf("coraza data dir: %w", err)
	}
	if err := ensureWritableTempDir(cfg.DataDir); err != nil {
		return nil, fmt.Errorf("coraza temp dir: %w", err)
	}
	mode := "DetectionOnly"
	if block {
		mode = "On"
	}
	limit := int64(cfg.RequestBodyLimitKB) * 1024
	inMemory := limit
	if inMemory > 128*1024 {
		inMemory = 128 * 1024
	}
	customRules := cfg.CustomRules
	if customRules != "" {
		customRules += "\n"
	}
	disabledIDs, err := normalizeDisabledRuleIDs(cfg.DisabledRuleIDs)
	if err != nil {
		return nil, fmt.Errorf("disabled rule ids: %w", err)
	}
	disabledLine := ""
	if len(disabledIDs) > 0 {
		disabledLine = "SecRuleRemoveById " + strings.Join(disabledIDs, " ") + "\n"
	}
	directives := fmt.Sprintf(`
Include @coraza.conf-recommended
SecRuleEngine %s
SecRequestBodyAccess On
SecRequestBodyLimit %d
SecRequestBodyInMemoryLimit %d
SecRequestBodyLimitAction ProcessPartial
SecResponseBodyAccess Off
SecAuditEngine Off
SecDataDir %s
Include @crs-setup.conf.example
SecAction "id:900000,phase:1,pass,t:none,nolog,setvar:tx.blocking_paranoia_level=%d"
SecAction "id:900001,phase:1,pass,t:none,nolog,setvar:tx.detection_paranoia_level=%d"
SecAction "id:900110,phase:1,pass,t:none,nolog,setvar:tx.inbound_anomaly_score_threshold=%d,setvar:tx.outbound_anomaly_score_threshold=%d"
Include @owasp_crs/*.conf
%s%s`, mode, limit, inMemory, cfg.DataDir, cfg.ParanoiaLevel, cfg.ParanoiaLevel, cfg.AnomalyThreshold, cfg.AnomalyThreshold, customRules, disabledLine)
	waf, err := coraza.NewWAF(coraza.NewWAFConfig().WithRootFS(mergefs.Merge(crs.FS, corazaconf.FS)).WithDirectives(directives))
	if err != nil {
		return nil, fmt.Errorf("coraza build: %w", err)
	}
	return waf, nil
}

// recordingBody keeps a copy of the bytes Coraza reads from the request body.
// After processing, the original stream is reconstructed from the recorded
// prefix and the unread remainder, independent of the transaction lifetime.
// Bodies above a small in-memory threshold are spooled to a temporary file so
// inspected uploads do not keep large buffers in RAM.
const recordingMemoryLimit = 1 << 20 // 1 MiB

type recordingBody struct {
	r    io.ReadCloser
	dir  string
	buf  bytes.Buffer
	file *os.File
	path string
}

func (b *recordingBody) Read(p []byte) (int, error) {
	n, err := b.r.Read(p)
	if n > 0 {
		if werr := b.record(p[:n]); werr != nil {
			return n, werr
		}
	}
	return n, err
}

func (b *recordingBody) record(p []byte) error {
	if b.file == nil && b.dir != "" && b.buf.Len()+len(p) > recordingMemoryLimit {
		if f, err := os.CreateTemp(b.dir, "bastion-body-*"); err == nil {
			if _, werr := f.Write(b.buf.Bytes()); werr == nil {
				b.file = f
				b.path = f.Name()
				b.buf.Reset()
			} else {
				_ = f.Close()
				_ = os.Remove(f.Name())
			}
		}
	}
	if b.file != nil {
		_, err := b.file.Write(p)
		return err
	}
	_, err := b.buf.Write(p)
	return err
}

func (b *recordingBody) Close() error { return nil }

func (b *recordingBody) replay() io.ReadCloser {
	if b.file != nil {
		if _, err := b.file.Seek(0, io.SeekStart); err == nil {
			path := b.path
			b.path = ""
			// On Unix, unlink immediately so an early blocked request cannot
			// leave the spool file behind even if the body is not consumed.
			if err := os.Remove(path); err == nil {
				path = ""
			}
			return &replayBody{reader: io.MultiReader(b.file, b.r), orig: b.r, file: b.file, path: path}
		}
		_ = b.file.Close()
		if b.path != "" {
			_ = os.Remove(b.path)
		}
		return b.r
	}
	return &replayBody{reader: io.MultiReader(bytes.NewReader(b.buf.Bytes()), b.r), orig: b.r}
}

type replayBody struct {
	reader io.Reader
	orig   io.ReadCloser
	file   *os.File
	path   string
}

func (b *replayBody) Read(p []byte) (int, error) { return b.reader.Read(p) }

func (b *replayBody) Close() error {
	var err error
	if b.orig != nil {
		if cerr := b.orig.Close(); cerr != nil {
			err = cerr
		}
	}
	if b.file != nil {
		_ = b.file.Close()
		b.file = nil
	}
	if b.path != "" {
		_ = os.Remove(b.path)
		b.path = ""
	}
	return err
}

// Process runs one request through the audit or blocking Coraza instance.
// The request body is restored so the upstream still receives it.
func (e *Engine) Process(r *http.Request, clientIP string, block bool) Result {
	if e == nil || r == nil {
		return Result{}
	}
	e.mu.RLock()
	waf := e.audit
	if block {
		waf = e.block
	}
	dataDir := e.cfg.DataDir
	e.mu.RUnlock()
	if waf == nil {
		return Result{}
	}

	tx := waf.NewTransaction()
	res := Result{TransactionID: tx.ID()}
	defer func() { _ = tx.Close() }()

	if clientIP != "" {
		tx.ProcessConnection(clientIP, 0, "", 0)
	}
	tx.ProcessURI(r.URL.String(), r.Method, r.Proto)
	for k, vals := range r.Header {
		for _, v := range vals {
			tx.AddRequestHeader(k, v)
		}
	}
	if r.Host != "" {
		tx.AddRequestHeader("Host", r.Host)
		tx.SetServerName(r.Host)
	}
	for _, te := range r.TransferEncoding {
		tx.AddRequestHeader("Transfer-Encoding", te)
	}

	var it *types.Interruption
	var rec *recordingBody
	it = tx.ProcessRequestHeaders()
	if it == nil {
		if tx.IsRequestBodyAccessible() && r.Body != nil && r.Body != http.NoBody {
			rec = &recordingBody{r: r.Body, dir: dataDir}
			r.Body = rec
			it, _, _ = tx.ReadRequestBodyFrom(r.Body)
			if it == nil {
				it, _ = tx.ProcessRequestBody()
			}
		} else {
			it, _ = tx.ProcessRequestBody()
		}
	}

	tx.ProcessLogging()
	if rec != nil {
		r.Body = rec.replay()
	}
	if it != nil {
		res.Interrupted = true
		res.Action = it.Action
		res.Status = it.Status
	}
	for _, m := range tx.MatchedRules() {
		rule := m.Rule()
		sev := rule.Severity().String()
		if sev == "unknown" && (hasRuleTag(rule.Tags(), "OWASP_CRS") || (rule.ID() >= 900000 && rule.ID() < 1000000)) {
			// Skip CRS meta/anomaly-scoring and setup rules; the detection
			// rules carry the useful rule ID, message and severity for the
			// audit log. Custom rules (IDs >= 1000000 recommended) without an
			// explicit severity stay visible.
			continue
		}
		res.Matches = append(res.Matches, Match{
			RuleID:   strconv.Itoa(rule.ID()),
			Message:  m.Message(),
			Data:     m.Data(),
			Severity: sev,
			Tags:     strings.Join(rule.Tags(), ","),
			Phase:    strconv.Itoa(int(rule.Phase())),
		})
	}
	return res
}

func hasRuleTag(tags []string, want string) bool {
	for _, tag := range tags {
		if strings.EqualFold(strings.TrimSpace(tag), want) {
			return true
		}
	}
	return false
}
