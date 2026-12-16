package accesslog

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"time"
)

type Entry struct {
	Time        time.Time `json:"time"`
	Seq         uint64    `json:"-"`
	ClientIP    string    `json:"client_ip"`
	Host        string    `json:"host"`
	Domain      string    `json:"domain"`
	SiteID      string    `json:"site_id"`
	Method      string    `json:"method"`
	Path        string    `json:"path"`
	Status      int       `json:"status"`
	Bytes       int64     `json:"bytes"`
	DurationMs  int64     `json:"duration_ms"`
	Blocked     bool      `json:"blocked"`
	BlockReason string    `json:"block_reason"`
	Country     string    `json:"country"`
	UserAgent   string    `json:"user_agent"`
	Referer     string    `json:"referer"`
	Proto       string    `json:"proto"`
	Admin       bool      `json:"admin"`
	Worker      string    `json:"worker,omitempty"`

	// Computed for API responses (not persisted in JSONL/ring entries).
	AgentLabel    string `json:"agent_label,omitempty"`
	AgentCategory string `json:"agent_category,omitempty"`
	AgentBot      bool   `json:"agent_is_bot,omitempty"`
}

type SiteStat struct {
	Domain  string `json:"domain"`
	Total   int64  `json:"total"`
	Blocked int64  `json:"blocked"`
}

type CountryStat struct {
	Country string `json:"country"`
	Count   int64  `json:"count"`
}

type Stats struct {
	UptimeSeconds    int64            `json:"uptime_seconds"`
	Total            int64            `json:"total"`
	Blocked          int64            `json:"blocked"`
	Allowed          int64            `json:"allowed"`
	ByStatus         map[string]int64 `json:"by_status"`
	ByReason         map[string]int64 `json:"by_reason"`
	TopSites         []SiteStat       `json:"top_sites"`
	BlockedCountries []CountryStat    `json:"blocked_countries"`
	RPS              float64          `json:"rps"`
}

type Query struct {
	Site         string
	Blocked      *bool
	Status       int
	Reason       string
	Search       string
	Worker       string
	Limit        int
	Offset       int
	ExcludeAdmin bool
	Domains      map[string]bool
}

type LogFile struct {
	Name     string    `json:"name"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
}

type Logger struct {
	mu      sync.RWMutex
	cap     int
	entries []Entry
	head    int
	count   int

	started    time.Time
	statsSince time.Time

	total            int64
	blocked          int64
	byStatus         map[int]int64
	byReason         map[string]int64
	sites            map[string]*SiteStat
	blockedCountries map[string]int64

	windowCache      map[int64]windowCacheEntry
	windowRefreshing map[int64]bool

	dir          string
	aggregateDir string
	worker       string
	writeCh      chan Entry
	stopCh       chan struct{}
	doneCh       chan struct{}
	tailStop     chan struct{}
	tailDone     chan struct{}
	tailFile     string
	tailOffset   int64
	tailPartial  []byte

	curDate string
	file    *os.File
	writer  *bufio.Writer

	combined  *os.File
	combinedW *bufio.Writer

	seq     uint64
	nextSub uint64
	subs    map[uint64]chan Entry

	topMu    sync.Mutex
	topCache map[string]topCacheEntry

	siteStatsMu         sync.Mutex
	siteStatsCache      map[string]siteStatsCacheEntry
	siteStatsRefreshing map[string]bool

	siteDayMu    sync.Mutex
	siteDayCache map[string]siteDayEntry

	topRefreshing map[string]bool
}

func New(capacity int) *Logger {
	return newLogger("", capacity)
}

// NewWithPersistence creates the logger. Access log entries are always
// written to writeDir. When aggregateDir is set (on the master), queries and
// statistics read the aggregated files from rsyslog instead of the local
// directory, so every worker's traffic is visible.
func NewWithPersistence(writeDir, aggregateDir string, capacity, retentionDays int) *Logger {
	l := newLogger(writeDir, capacity)
	l.aggregateDir = strings.TrimSpace(aggregateDir)
	if l.aggregateDir != "" {
		// Only switch to the aggregated view when the master's rsyslog
		// directory actually exists. Workers keep reading local logs.
		if fi, err := os.Stat(l.aggregateDir); err != nil || !fi.IsDir() {
			l.aggregateDir = ""
		} else {
			// On the master the process writes its own entries straight into
			// the aggregate directory; rsyslog only appends remote workers.
			l.dir = l.aggregateDir
			writeDir = l.aggregateDir
			l.cleanupDir(l.aggregateDir, retentionDays)
		}
	}
	if writeDir == "" {
		if l.aggregateDir != "" {
			l.loadRecent()
		}
		return l
	}
	if err := os.MkdirAll(writeDir, 0o750); err != nil {
		log.Printf("accesslog: mkdir %s: %v", writeDir, err)
		l.dir = ""
		if l.aggregateDir != "" {
			l.loadRecent()
		}
		return l
	}
	l.cleanupOld(retentionDays)
	l.loadRecent()
	if f, err := os.OpenFile(filepath.Join(writeDir, "access.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o640); err == nil {
		l.combined = f
		l.combinedW = bufio.NewWriterSize(f, 64*1024)
	}
	l.writeCh = make(chan Entry, 8192)
	l.stopCh = make(chan struct{})
	l.doneCh = make(chan struct{})
	go l.writerLoop()
	if l.aggregateDir != "" {
		// The master's own entries are added by Record; rsyslog appends the
		// workers' entries to the aggregate file, so tail it to keep the live
		// view and the in-memory ring complete.
		l.tailStop = make(chan struct{})
		l.tailDone = make(chan struct{})
		// Capture the current end synchronously so entries appended right
		// after startup are not skipped by a late goroutine initialization.
		l.initTail()
		go l.tailLoop()
	}
	return l
}

func newLogger(dir string, capacity int) *Logger {
	if capacity <= 0 {
		capacity = 10000
	}
	now := time.Now()
	return &Logger{
		cap:              capacity,
		entries:          make([]Entry, capacity),
		started:          now,
		statsSince:       now,
		byStatus:         map[int]int64{},
		byReason:         map[string]int64{},
		sites:            map[string]*SiteStat{},
		blockedCountries: map[string]int64{},
		dir:              dir,
		subs:             map[uint64]chan Entry{},
	}
}

// SetWorker tags new entries with the worker name. Existing files keep the
// worker that wrote them.
func (l *Logger) SetWorker(name string) {
	l.mu.Lock()
	l.worker = strings.TrimSpace(name)
	l.mu.Unlock()
}

// readDir is the directory queried for logs. On the master this is the rsyslog
// aggregate directory; elsewhere it is the local write directory.
func (l *Logger) readDir() string {
	l.mu.RLock()
	defer l.mu.RUnlock()
	if l.aggregateDir != "" {
		return l.aggregateDir
	}
	return l.dir
}

func (l *Logger) Record(e Entry) {
	if e.Time.IsZero() {
		e.Time = time.Now()
	}
	l.mu.Lock()
	if e.Worker == "" {
		e.Worker = l.worker
	}
	l.seq++
	e.Seq = l.seq
	l.addToMemory(e)
	l.publish(e)
	l.mu.Unlock()

	if l.writeCh != nil {
		select {
		case l.writeCh <- e:
		default:
		}
	}
}

// ingest adds an entry read from the aggregate file to the in-memory ring and
// live subscribers. It is used for worker entries that rsyslog appended and
// therefore never passed through Record.
func (l *Logger) ingest(e Entry) {
	l.mu.Lock()
	l.seq++
	e.Seq = l.seq
	l.addToMemory(e)
	l.publish(e)
	l.mu.Unlock()
}

// addToMemory must be called with l.mu held.
func (l *Logger) addToMemory(e Entry) {
	l.entries[l.head] = e
	l.head = (l.head + 1) % l.cap
	if l.count < l.cap {
		l.count++
	}
	if e.Admin {
		return
	}
	l.total++
	l.byStatus[e.Status]++
	if e.Blocked {
		l.blocked++
		l.byReason[e.BlockReason]++
		if e.Country != "" {
			l.blockedCountries[e.Country]++
		}
	}
	if e.Domain != "" {
		ss := l.sites[e.Domain]
		if ss == nil {
			ss = &SiteStat{Domain: e.Domain}
			l.sites[e.Domain] = ss
		}
		ss.Total++
		if e.Blocked {
			ss.Blocked++
		}
	}
}

// publish must be called with l.mu held.
func (l *Logger) publish(e Entry) {
	for _, ch := range l.subs {
		select {
		case ch <- e:
		default:
		}
	}
}

func (l *Logger) currentWorker() string {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.worker
}

// tailLoop follows the daily aggregate file on the master. New lines written
// by rsyslog (workers) are fed into the ring buffer and the live subscribers.
// The master's own entries are skipped because Record already added them.
func (l *Logger) initTail() {
	files, _ := l.Files()
	if len(files) == 0 {
		return
	}
	l.tailFile = files[len(files)-1].Name
	if fi, err := os.Stat(filepath.Join(l.readDir(), l.tailFile)); err == nil {
		l.tailOffset = fi.Size()
	}
}

func (l *Logger) tailLoop() {
	defer close(l.tailDone)

	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-l.tailStop:
			return
		case <-ticker.C:
		}

		dir := l.readDir()
		files, err := l.Files()
		if err != nil || len(files) == 0 {
			continue
		}
		latest := files[len(files)-1].Name
		if latest != l.tailFile {
			l.tailFile = latest
			l.tailOffset = 0
			l.tailPartial = nil
		}

		path := filepath.Join(dir, l.tailFile)
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		fi, err := f.Stat()
		if err != nil {
			_ = f.Close()
			continue
		}
		size := fi.Size()
		if size < l.tailOffset {
			l.tailOffset = 0
			l.tailPartial = nil
		}
		if size == l.tailOffset {
			_ = f.Close()
			continue
		}
		toRead := size - l.tailOffset
		const maxRead = int64(4 << 20)
		if toRead > maxRead {
			toRead = maxRead
		}
		if _, err := f.Seek(l.tailOffset, io.SeekStart); err != nil {
			_ = f.Close()
			continue
		}
		buf := make([]byte, toRead)
		n, _ := io.ReadFull(f, buf)
		_ = f.Close()
		if n <= 0 {
			continue
		}
		l.tailOffset += int64(n)

		data := append(l.tailPartial, buf[:n]...)
		lines := strings.Split(string(data), "\n")
		l.tailPartial = []byte(lines[len(lines)-1])
		worker := l.currentWorker()
		for _, line := range lines[:len(lines)-1] {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			var e Entry
			if json.Unmarshal([]byte(line), &e) != nil {
				continue
			}
			if worker != "" && e.Worker == worker {
				continue
			}
			l.ingest(e)
		}
	}
}

// Subscribe returns a buffered stream of future entries. The returned cancel
// function is safe to call multiple times.
func (l *Logger) Subscribe() (uint64, <-chan Entry, func()) {
	ch := make(chan Entry, 512)
	l.mu.Lock()
	l.nextSub++
	id := l.nextSub
	if l.subs == nil {
		l.subs = map[uint64]chan Entry{}
	}
	l.subs[id] = ch
	l.mu.Unlock()

	cancel := func() {
		l.mu.Lock()
		if c, ok := l.subs[id]; ok {
			delete(l.subs, id)
			close(c)
		}
		l.mu.Unlock()
	}
	return id, ch, cancel
}

// Matches exposes the same filter used by the paged log query for the live
// stream handler.
func Matches(e Entry, q Query) bool {
	return match(e, q)
}

func (l *Logger) Close() {
	if l.tailStop != nil {
		close(l.tailStop)
		<-l.tailDone
	}
	if l.writeCh == nil {
		return
	}
	close(l.stopCh)
	<-l.doneCh
	if l.combinedW != nil {
		_ = l.combinedW.Flush()
	}
	if l.combined != nil {
		_ = l.combined.Close()
	}
}

func (l *Logger) writerLoop() {
	defer close(l.doneCh)
	ticker := time.NewTicker(750 * time.Millisecond)
	defer ticker.Stop()
	batch := make([]Entry, 0, 256)

	flush := func() {
		if len(batch) == 0 {
			return
		}
		l.writeBatch(batch)
		batch = batch[:0]
	}

	for {
		select {
		case e := <-l.writeCh:
			batch = append(batch, e)
			if len(batch) >= 256 {
				flush()
			}
		case <-ticker.C:
			flush()
		case <-l.stopCh:
			for {
				select {
				case e := <-l.writeCh:
					batch = append(batch, e)
				default:
					flush()
					l.closeFile()
					return
				}
			}
		}
	}
}

// FormatCombined renders one entry exactly like the access.log combined line.
func FormatCombined(e Entry) string {
	proto := e.Proto
	if proto == "" {
		proto = "HTTP/1.1"
	}
	ref := e.Referer
	if ref == "" {
		ref = "-"
	}
	ua := e.UserAgent
	if ua == "" {
		ua = "-"
	}
	path := e.Path
	if path == "" {
		path = "/"
	}
	return fmt.Sprintf("%s - - [%s] \"%s %s %s\" %d %d \"%s\" \"%s\"",
		e.ClientIP, e.Time.Format("02/Jan/2006:15:04:05 -0700"), e.Method, path, proto, e.Status, e.Bytes, ref, ua)
}

func (l *Logger) writeCombined(e Entry) {
	fmt.Fprintln(l.combinedW, FormatCombined(e))
}

func (l *Logger) writeBatch(batch []Entry) {
	today := time.Now().Format("2006-01-02")
	if l.curDate != today || l.file == nil {
		l.closeFile()
		if err := l.openFile(today); err != nil {
			log.Printf("accesslog: open file: %v", err)
			return
		}
	}
	enc := json.NewEncoder(l.writer)
	enc.SetEscapeHTML(false)
	for _, e := range batch {
		if err := enc.Encode(e); err != nil {
			return
		}
	}
	_ = l.writer.Flush()

	if l.combinedW != nil {
		for _, e := range batch {
			l.writeCombined(e)
		}
		_ = l.combinedW.Flush()
	}
}

func (l *Logger) openFile(date string) error {
	path := filepath.Join(l.dir, "access-"+date+".jsonl")
	// 0660 lets rsyslog (member of the bastion group) append remote workers'
	// entries to the same daily file on the master. Chmod after open because
	// the process umask would otherwise strip the group write bit.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o660)
	if err != nil {
		return err
	}
	_ = os.Chmod(path, 0o660)
	l.file = f
	l.writer = bufio.NewWriterSize(f, 64*1024)
	l.curDate = date
	return nil
}

func (l *Logger) closeFile() {
	if l.writer != nil {
		_ = l.writer.Flush()
	}
	if l.file != nil {
		_ = l.file.Close()
	}
	l.file = nil
	l.writer = nil
	l.curDate = ""
}

func (l *Logger) cleanupOld(days int) {
	l.cleanupDir(l.dir, days)
}

func (l *Logger) cleanupDir(dir string, days int) {
	if dir == "" {
		return
	}
	if days <= 0 {
		days = 30
	}
	cutoff := time.Now().AddDate(0, 0, -days)
	ents, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range ents {
		if e.IsDir() || !strings.HasPrefix(e.Name(), "access-") || !strings.HasSuffix(e.Name(), ".jsonl") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if info.ModTime().Before(cutoff) {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

func (l *Logger) loadRecent() {
	files, _ := l.Files()
	if len(files) == 0 {
		return
	}
	path := filepath.Join(l.readDir(), files[len(files)-1].Name)
	entries := readTail(path, l.cap)
	l.mu.Lock()
	for _, e := range entries {
		l.entries[l.head] = e
		l.head = (l.head + 1) % l.cap
		if l.count < l.cap {
			l.count++
		}
	}
	l.mu.Unlock()
	l.recomputeStats()
}

// recomputeStats rebuilds all counters from the in-memory ring buffer so the
// dashboard continues from the persisted logs after a restart.
func (l *Logger) recomputeStats() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.total = 0
	l.blocked = 0
	l.byStatus = map[int]int64{}
	l.byReason = map[string]int64{}
	l.sites = map[string]*SiteStat{}
	l.blockedCountries = map[string]int64{}

	var oldest time.Time
	for i := 0; i < l.count; i++ {
		idx := (l.head - l.count + i + l.cap*2) % l.cap
		e := l.entries[idx]
		if e.Time.IsZero() {
			continue
		}
		if oldest.IsZero() || e.Time.Before(oldest) {
			oldest = e.Time
		}
		if !e.Admin {
			l.total++
			l.byStatus[e.Status]++
			if e.Blocked {
				l.blocked++
				l.byReason[e.BlockReason]++
				if e.Country != "" {
					l.blockedCountries[e.Country]++
				}
			}
			if e.Domain != "" {
				ss := l.sites[e.Domain]
				if ss == nil {
					ss = &SiteStat{Domain: e.Domain}
					l.sites[e.Domain] = ss
				}
				ss.Total++
				if e.Blocked {
					ss.Blocked++
				}
			}
		}
	}
	if !oldest.IsZero() {
		l.statsSince = oldest
	}
}

func (l *Logger) Files() ([]LogFile, error) {
	dir := l.readDir()
	if dir == "" {
		return nil, nil
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []LogFile
	for _, e := range ents {
		if e.IsDir() || !strings.HasPrefix(e.Name(), "access-") || !strings.HasSuffix(e.Name(), ".jsonl") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, LogFile{Name: e.Name(), Size: info.Size(), Modified: info.ModTime()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (l *Logger) QueryFile(name string, q Query) ([]Entry, int) {
	dir := l.readDir()
	if dir == "" || name == "" {
		return nil, 0
	}
	if strings.ContainsAny(name, "/\\") || !strings.HasPrefix(name, "access-") || !strings.HasSuffix(name, ".jsonl") {
		return nil, 0
	}
	f, err := os.Open(filepath.Join(dir, name))
	if err != nil {
		return nil, 0
	}
	defer f.Close()

	limit := q.Limit
	if limit <= 0 || limit > 5000 {
		limit = 300
	}
	offset := q.Offset
	if offset < 0 {
		offset = 0
	}

	countMatches := func() int {
		total := 0
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 64*1024), 2*1024*1024)
		for sc.Scan() {
			var e Entry
			if json.Unmarshal(sc.Bytes(), &e) != nil {
				continue
			}
			if match(e, q) {
				total++
			}
		}
		return total
	}
	total := countMatches()
	if offset >= total {
		return []Entry{}, total
	}
	if _, err := f.Seek(0, 0); err != nil {
		return []Entry{}, total
	}

	// Second pass: collect only the requested page. The file is oldest-first,
	// but the UI paginates newest-first, so translate the reverse offset into
	// a forward window [total-offset-limit, total-offset).
	start := total - offset - limit
	if start < 0 {
		start = 0
	}
	end := total - offset
	out := make([]Entry, 0, min(limit, end-start))
	seen := 0
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 2*1024*1024)
	for sc.Scan() {
		var e Entry
		if json.Unmarshal(sc.Bytes(), &e) != nil {
			continue
		}
		if !match(e, q) {
			continue
		}
		if seen >= start && seen < end {
			out = append(out, e)
		}
		seen++
		if seen >= end {
			break
		}
	}
	// Return the page newest-first.
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, total
}

func (l *Logger) Query(q Query) ([]Entry, int) {
	l.mu.RLock()
	defer l.mu.RUnlock()

	limit := q.Limit
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	offset := q.Offset
	if offset < 0 {
		offset = 0
	}
	out := make([]Entry, 0, limit)
	total := 0
	for i := 0; i < l.count; i++ {
		idx := (l.head - 1 - i + l.cap*2) % l.cap
		e := l.entries[idx]
		if !match(e, q) {
			continue
		}
		if total >= offset && len(out) < limit {
			out = append(out, e)
		}
		total++
	}
	return out, total
}

func match(e Entry, q Query) bool {
	if q.ExcludeAdmin && e.Admin {
		return false
	}
	if q.Worker != "" && !strings.EqualFold(e.Worker, q.Worker) {
		return false
	}
	if q.Domains != nil && !q.Domains[e.Domain] {
		return false
	}
	if q.Site != "" && !strings.EqualFold(e.Domain, q.Site) && !strings.EqualFold(e.Host, q.Site) {
		return false
	}
	if q.Blocked != nil && e.Blocked != *q.Blocked {
		return false
	}
	if q.Status != 0 && e.Status != q.Status {
		return false
	}
	if q.Reason != "" && !strings.Contains(strings.ToLower(e.BlockReason), strings.ToLower(q.Reason)) {
		return false
	}
	if q.Search != "" {
		s := strings.ToLower(q.Search)
		if !strings.Contains(strings.ToLower(e.Path), s) &&
			!strings.Contains(strings.ToLower(e.ClientIP), s) &&
			!strings.Contains(strings.ToLower(e.Host), s) {
			return false
		}
	}
	return true
}

// SiteRangeStats is the per-site aggregation used by the site statistics page.
type SiteRangeStats struct {
	Total    int64            `json:"total"`
	Blocked  int64            `json:"blocked"`
	Allowed  int64            `json:"allowed"`
	ByStatus map[string]int64 `json:"by_status"`
	ByReason map[string]int64 `json:"by_reason"`
}

// blockReasonLabel returns the reason shown in logs and statistics. For GeoIP
// blocks the country code is appended so both views show which country
// triggered the rule; older lines only contain "geoip".
func blockReasonLabel(e Entry) string {
	r := e.BlockReason
	if r == "geoip" && e.Country != "" {
		return "geoip (" + e.Country + ")"
	}
	if r == "" {
		return "unknown"
	}
	return r
}

// normalizeHost lowercases a Host header and strips an optional port.
func normalizeHost(h string) string {
	h = strings.ToLower(strings.TrimSpace(h))
	if strings.HasPrefix(h, "[") {
		if i := strings.LastIndex(h, "]"); i > 0 {
			return h[1:i]
		}
	}
	if i := strings.LastIndexByte(h, ':'); i >= 0 && strings.Count(h, ":") == 1 {
		return h[:i]
	}
	return h
}

type siteStatsCacheEntry struct {
	at    time.Time
	stats map[string]SiteRangeStats
}

// siteDayEntry caches the full-day aggregation of one completed log file for
// a fixed host mapping. Completed day files are immutable, so a size check is
// enough to invalidate the rare late rsyslog write.
type siteDayEntry struct {
	size  int64
	at    time.Time
	stats map[string]SiteRangeStats
}

// SiteStatsSince aggregates log entries per canonical site domain since the
// given time. hostToDomain maps every hostname (primary domain and alias
// domains, lowercase) to the site's primary domain. Entries that were blocked
// before the site lookup (blacklist, CrowdSec) carry no Domain and are
// attributed via their Host header. A zero since means "everything retained".
// Completed day files are cached; only the current day and the boundary day
// are re-read. Results are cached for two minutes.
func (l *Logger) SiteStatsSince(since time.Time, hostToDomain map[string]string) map[string]SiteRangeStats {
	if len(hostToDomain) == 0 {
		return map[string]SiteRangeStats{}
	}
	if !since.IsZero() {
		// Round the window so the cache key stays stable for a few minutes
		// instead of changing every minute.
		since = since.Truncate(5 * time.Minute)
	}
	key := siteStatsKey(since, hostToDomain)
	hostKey := siteHostKey(hostToDomain)
	l.siteStatsMu.Lock()
	if l.siteStatsCache != nil {
		if e, ok := l.siteStatsCache[key]; ok {
			if time.Since(e.at) < 2*time.Minute {
				st := e.stats
				l.siteStatsMu.Unlock()
				return st
			}
			// Serve the stale snapshot immediately and refresh in the
			// background so a statistics request never waits for the scan.
			stale := e.stats
			if !l.siteStatsRefreshing[key] {
				if l.siteStatsRefreshing == nil {
					l.siteStatsRefreshing = map[string]bool{}
				}
				l.siteStatsRefreshing[key] = true
				l.siteStatsMu.Unlock()
				go func() {
					out := l.computeSiteStatsSince(since, hostToDomain)
					l.siteStatsMu.Lock()
					if l.siteStatsCache == nil || len(l.siteStatsCache) > 50 {
						l.siteStatsCache = map[string]siteStatsCacheEntry{}
					}
					l.siteStatsCache[key] = siteStatsCacheEntry{at: time.Now(), stats: out}
					delete(l.siteStatsRefreshing, key)
					l.siteStatsMu.Unlock()
				}()
				return stale
			}
			l.siteStatsMu.Unlock()
			return stale
		}
	}
	l.siteStatsMu.Unlock()
	// No snapshot for this bucket: use the newest snapshot for the same host
	// mapping while refreshing, so a bucket rollover never blocks a request.
	l.siteStatsMu.Lock()
	var best siteStatsCacheEntry
	var bestAt time.Time
	suffix := "|" + hostKey
	for k, e := range l.siteStatsCache {
		if strings.HasSuffix(k, suffix) && e.at.After(bestAt) {
			best, bestAt = e, e.at
		}
	}
	if !bestAt.IsZero() {
		stale := best.stats
		if !l.siteStatsRefreshing[key] {
			if l.siteStatsRefreshing == nil {
				l.siteStatsRefreshing = map[string]bool{}
			}
			l.siteStatsRefreshing[key] = true
			l.siteStatsMu.Unlock()
			go func() {
				out := l.computeSiteStatsSince(since, hostToDomain)
				l.siteStatsMu.Lock()
				if l.siteStatsCache == nil || len(l.siteStatsCache) > 50 {
					l.siteStatsCache = map[string]siteStatsCacheEntry{}
				}
				l.siteStatsCache[key] = siteStatsCacheEntry{at: time.Now(), stats: out}
				delete(l.siteStatsRefreshing, key)
				l.siteStatsMu.Unlock()
			}()
			return stale
		}
		l.siteStatsMu.Unlock()
		return stale
	}
	l.siteStatsMu.Unlock()
	out := l.computeSiteStatsSince(since, hostToDomain)
	l.siteStatsMu.Lock()
	if l.siteStatsCache == nil || len(l.siteStatsCache) > 50 {
		l.siteStatsCache = map[string]siteStatsCacheEntry{}
	}
	l.siteStatsCache[key] = siteStatsCacheEntry{at: time.Now(), stats: out}
	l.siteStatsMu.Unlock()
	return out
}

func (l *Logger) computeSiteStatsSince(since time.Time, hostToDomain map[string]string) map[string]SiteRangeStats {
	out := map[string]SiteRangeStats{}
	dir := l.readDir()
	if dir == "" {
		return out
	}
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	hostKey := siteHostKey(hostToDomain)
	files, _ := l.Files()
	for _, f := range files {
		dayStart, ok := logFileDay(f.Name)
		if !ok {
			continue
		}
		dayEnd := dayStart.AddDate(0, 0, 1)
		if !since.IsZero() && !dayEnd.After(since) {
			continue
		}
		path := filepath.Join(dir, f.Name)
		fullDay := since.IsZero() || !dayStart.Before(since)
		if fullDay && dayStart.Before(today) {
			// A completed day: reuse the cached aggregate.
			mergeSiteStats(out, l.siteDayStats(path, f.Name, hostKey, hostToDomain))
			continue
		}
		scanSiteStatsFile(path, since, hostToDomain, out)
	}
	for d, st := range out {
		st.Allowed = st.Total - st.Blocked
		out[d] = st
	}
	return out
}

// siteDayStats returns the cached full-day aggregate for one file. The file
// size is part of the cache key so a late rsyslog append is picked up.
func (l *Logger) siteDayStats(path, name, hostKey string, hostToDomain map[string]string) map[string]SiteRangeStats {
	fi, err := os.Stat(path)
	if err != nil {
		return nil
	}
	key := name + "|" + hostKey
	l.siteDayMu.Lock()
	defer l.siteDayMu.Unlock()
	if l.siteDayCache == nil {
		l.siteDayCache = map[string]siteDayEntry{}
	}
	if e, ok := l.siteDayCache[key]; ok && e.size == fi.Size() {
		return e.stats
	}
	stats := map[string]SiteRangeStats{}
	scanSiteStatsFile(path, time.Time{}, hostToDomain, stats)
	if len(l.siteDayCache) > 200 {
		for k, e := range l.siteDayCache {
			if time.Since(e.at) > 2*time.Hour {
				delete(l.siteDayCache, k)
			}
		}
		if len(l.siteDayCache) > 200 {
			l.siteDayCache = map[string]siteDayEntry{}
		}
	}
	l.siteDayCache[key] = siteDayEntry{size: fi.Size(), at: time.Now(), stats: stats}
	return stats
}

func scanSiteStatsFile(path string, since time.Time, hostToDomain map[string]string, out map[string]SiteRangeStats) {
	fh, err := os.Open(path)
	if err != nil {
		return
	}
	defer fh.Close()
	sc := bufio.NewScanner(fh)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for sc.Scan() {
		var e Entry
		if json.Unmarshal(sc.Bytes(), &e) != nil {
			continue
		}
		if e.Admin {
			continue
		}
		if !since.IsZero() && e.Time.Before(since) {
			continue
		}
		domain := hostToDomain[strings.ToLower(e.Domain)]
		if domain == "" {
			domain = hostToDomain[normalizeHost(e.Host)]
		}
		if domain == "" {
			continue
		}
		st, ok := out[domain]
		if !ok {
			st = SiteRangeStats{ByStatus: map[string]int64{}, ByReason: map[string]int64{}}
		}
		st.Total++
		st.ByStatus[statusLabel(e.Status)]++
		if e.Blocked {
			st.Blocked++
			st.ByReason[blockReasonLabel(e)]++
		}
		out[domain] = st
	}
}

func mergeSiteStats(dst, src map[string]SiteRangeStats) {
	for domain, s := range src {
		cur, ok := dst[domain]
		if !ok {
			cur = SiteRangeStats{ByStatus: map[string]int64{}, ByReason: map[string]int64{}}
		}
		cur.Total += s.Total
		cur.Blocked += s.Blocked
		for k, v := range s.ByStatus {
			cur.ByStatus[k] += v
		}
		for k, v := range s.ByReason {
			cur.ByReason[k] += v
		}
		dst[domain] = cur
	}
}

func logFileDay(name string) (time.Time, bool) {
	n := strings.TrimSuffix(strings.TrimPrefix(name, "access-"), ".jsonl")
	d, err := time.ParseInLocation("2006-01-02", n, time.Local)
	return d, err == nil
}

func siteHostKey(hostToDomain map[string]string) string {
	keys := make([]string, 0, len(hostToDomain))
	for k := range hostToDomain {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return strings.Join(keys, ",")
}

func siteStatsKey(since time.Time, hostToDomain map[string]string) string {
	return fmt.Sprintf("%d|%s", since.Unix()/60, siteHostKey(hostToDomain))
}

// StatsFor aggregates persisted log entries since the given time (max 2m cache).
func (l *Logger) StatsFor(since time.Time) Stats {
	return l.statsFor(since, nil, true)
}

// StatsForDomains aggregates only entries for the given domains. Used for
// tenant-scoped dashboard statistics; not cached to avoid cross-tenant leaks.
func (l *Logger) StatsForDomains(since time.Time, domains map[string]bool) Stats {
	return l.statsFor(since, domains, false)
}

// WarmStats pre-computes the common statistics windows in the background so
// the first request after a restart does not wait for the log scan. The
// regular stale-while-revalidate caches keep the values fresh afterwards.
func (l *Logger) WarmStats(hostToDomain map[string]string) {
	if l == nil || len(hostToDomain) == 0 {
		return
	}
	go func() {
		select {
		case <-time.After(5 * time.Second):
		case <-l.stopCh:
			return
		}
		l.warmStats(hostToDomain, time.Now())
	}()
}

func (l *Logger) warmStats(hostToDomain map[string]string, now time.Time) {
	l.TopStatsSince(TopQuery{Since: now.Add(-time.Hour), Limit: 10})
	for _, d := range []time.Duration{24 * time.Hour, 7 * 24 * time.Hour, 30 * 24 * time.Hour, 0} {
		var since time.Time
		if d > 0 {
			since = now.Add(-d)
		}
		l.SiteStatsSince(since, hostToDomain)
		l.TopStatsSince(TopQuery{Since: since, Limit: 10})
	}
	l.mu.RLock()
	since := l.statsSince
	l.mu.RUnlock()
	l.StatsFor(since)
	l.StatsFor(now.Add(-24 * time.Hour))
	// The warmup scans large log ranges and builds temporary maps. Return the
	// freed pages to the OS instead of keeping the peak heap resident.
	debug.FreeOSMemory()
}

type windowCacheEntry struct {
	at    time.Time
	stats Stats
}

func (l *Logger) statsFor(since time.Time, domains map[string]bool, cache bool) Stats {
	if !since.IsZero() {
		// Round the window so the cache key stays stable for a few minutes.
		since = since.Truncate(5 * time.Minute)
	}
	if !cache {
		return l.computeStatsFor(since, domains)
	}
	sinceMin := since.Unix() / 60
	l.mu.Lock()
	if l.windowCache == nil {
		l.windowCache = map[int64]windowCacheEntry{}
	}
	if e, ok := l.windowCache[sinceMin]; ok {
		if time.Since(e.at) < 2*time.Minute {
			st := e.stats
			l.mu.Unlock()
			return st
		}
		stale := e.stats
		if !l.windowRefreshing[sinceMin] {
			if l.windowRefreshing == nil {
				l.windowRefreshing = map[int64]bool{}
			}
			l.windowRefreshing[sinceMin] = true
			l.mu.Unlock()
			go func() {
				st := l.computeStatsFor(since, domains)
				l.mu.Lock()
				l.windowCache[sinceMin] = windowCacheEntry{at: time.Now(), stats: st}
				delete(l.windowRefreshing, sinceMin)
				l.mu.Unlock()
			}()
			return stale
		}
		l.mu.Unlock()
		return stale
	}
	// No snapshot for this bucket: use the newest existing snapshot while
	// refreshing, so a bucket rollover never blocks a dashboard request.
	var best windowCacheEntry
	var bestAt time.Time
	for _, e := range l.windowCache {
		if e.at.After(bestAt) {
			best, bestAt = e, e.at
		}
	}
	if !bestAt.IsZero() {
		stale := best.stats
		if !l.windowRefreshing[sinceMin] {
			if l.windowRefreshing == nil {
				l.windowRefreshing = map[int64]bool{}
			}
			l.windowRefreshing[sinceMin] = true
			l.mu.Unlock()
			go func() {
				st := l.computeStatsFor(since, domains)
				l.mu.Lock()
				l.windowCache[sinceMin] = windowCacheEntry{at: time.Now(), stats: st}
				delete(l.windowRefreshing, sinceMin)
				l.mu.Unlock()
			}()
			return stale
		}
		l.mu.Unlock()
		return stale
	}
	l.mu.Unlock()
	st := l.computeStatsFor(since, domains)
	l.mu.Lock()
	if len(l.windowCache) > 48 {
		cutoff := time.Now().Add(-30 * time.Minute)
		for k, e := range l.windowCache {
			if e.at.Before(cutoff) {
				delete(l.windowCache, k)
			}
		}
	}
	l.windowCache[sinceMin] = windowCacheEntry{at: time.Now(), stats: st}
	l.mu.Unlock()
	return st
}

func (l *Logger) computeStatsFor(since time.Time, domains map[string]bool) Stats {
	dir := l.readDir()

	st := Stats{ByStatus: map[string]int64{}, ByReason: map[string]int64{}}
	if dir == "" {
		return st
	}

	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	cutoffDate := today.AddDate(0, 0, -1)

	byStatusInt := map[int]int64{}
	byReason := map[string]int64{}
	sites := map[string]*SiteStat{}
	countries := map[string]int64{}
	var total, blocked int64

	files, _ := l.Files()
	for _, f := range files {
		name := strings.TrimSuffix(strings.TrimPrefix(f.Name, "access-"), ".jsonl")
		d, err := time.ParseInLocation("2006-01-02", name, time.Local)
		if err == nil && d.Before(cutoffDate) {
			continue
		}
		fh, err := os.Open(filepath.Join(dir, f.Name))
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(fh)
		sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
		for sc.Scan() {
			var e Entry
			if json.Unmarshal(sc.Bytes(), &e) != nil {
				continue
			}
			if e.Time.Before(since) || e.Admin {
				continue
			}
			total++
			byStatusInt[e.Status]++
			if e.Blocked {
				blocked++
				byReason[blockReasonLabel(e)]++
				if e.Country != "" {
					countries[e.Country]++
				}
			}
			if e.Domain != "" {
				ss := sites[e.Domain]
				if ss == nil {
					ss = &SiteStat{Domain: e.Domain}
					sites[e.Domain] = ss
				}
				ss.Total++
				if e.Blocked {
					ss.Blocked++
				}
			}
		}
		_ = fh.Close()
	}

	st.Total = total
	st.Blocked = blocked
	st.Allowed = total - blocked
	for code, n := range byStatusInt {
		st.ByStatus[statusLabel(code)] += n
	}
	for reason, n := range byReason {
		if reason == "" {
			reason = "unknown"
		}
		st.ByReason[reason] = n
	}
	sl := make([]SiteStat, 0, len(sites))
	for _, s := range sites {
		sl = append(sl, *s)
	}
	sort.Slice(sl, func(i, j int) bool { return sl[i].Total > sl[j].Total })
	if len(sl) > 10 {
		sl = sl[:10]
	}
	st.TopSites = sl
	cl := make([]CountryStat, 0, len(countries))
	for cc, n := range countries {
		cl = append(cl, CountryStat{Country: cc, Count: n})
	}
	sort.Slice(cl, func(i, j int) bool { return cl[i].Count > cl[j].Count })
	if len(cl) > 10 {
		cl = cl[:10]
	}
	st.BlockedCountries = cl
	if d := time.Since(since).Seconds(); d > 0 {
		st.RPS = float64(total) / d
	}
	return st
}

func (l *Logger) Stats() Stats {
	l.mu.RLock()
	aggregate := l.aggregateDir
	since := l.statsSince
	started := l.started
	l.mu.RUnlock()

	// On the master the aggregates contain every worker's traffic, so the
	// dashboard must count the files rather than the local ring buffer.
	if aggregate != "" {
		st := l.statsFor(since, nil, true)
		st.UptimeSeconds = int64(time.Since(started).Seconds())
		return st
	}

	l.mu.RLock()
	defer l.mu.RUnlock()

	st := Stats{
		UptimeSeconds: int64(time.Since(l.started).Seconds()),
		Total:         l.total,
		Blocked:       l.blocked,
		Allowed:       l.total - l.blocked,
		ByStatus:      map[string]int64{},
		ByReason:      map[string]int64{},
	}
	for code, n := range l.byStatus {
		st.ByStatus[statusLabel(code)] = n
	}
	for reason, n := range l.byReason {
		if reason == "" {
			reason = "unknown"
		}
		st.ByReason[reason] = n
	}
	sites := make([]SiteStat, 0, len(l.sites))
	for _, s := range l.sites {
		sites = append(sites, *s)
	}
	sort.Slice(sites, func(i, j int) bool { return sites[i].Total > sites[j].Total })
	if len(sites) > 10 {
		sites = sites[:10]
	}
	st.TopSites = sites

	countries := make([]CountryStat, 0, len(l.blockedCountries))
	for cc, n := range l.blockedCountries {
		countries = append(countries, CountryStat{Country: cc, Count: n})
	}
	sort.Slice(countries, func(i, j int) bool { return countries[i].Count > countries[j].Count })
	if len(countries) > 10 {
		countries = countries[:10]
	}
	st.BlockedCountries = countries

	if since.IsZero() {
		since = l.started
	}
	if d := time.Since(since).Seconds(); d > 0 {
		st.RPS = float64(st.Total) / d
	}
	return st
}

func readTail(path string, maxLines int) []Entry {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()

	const chunk = 256 * 1024
	stat, err := f.Stat()
	if err != nil {
		return nil
	}
	size := stat.Size()
	offset := size
	var data []byte
	for offset > 0 && countNewlines(data) <= maxLines {
		readSize := int64(chunk)
		if offset < readSize {
			readSize = offset
		}
		offset -= readSize
		buf := make([]byte, readSize)
		if _, err := f.ReadAt(buf, offset); err != nil && err != io.EOF {
			return nil
		}
		data = append(buf, data...)
	}

	lines := strings.Split(string(data), "\n")
	if len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	out := make([]Entry, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var e Entry
		if err := json.Unmarshal([]byte(line), &e); err == nil {
			out = append(out, e)
		}
	}
	return out
}

func countNewlines(b []byte) int {
	return strings.Count(string(b), "\n")
}

func statusLabel(code int) string {
	switch {
	case code >= 500:
		return "5xx"
	case code >= 400:
		return "4xx"
	case code >= 300:
		return "3xx"
	case code >= 200:
		return "2xx"
	default:
		return "other"
	}
}
