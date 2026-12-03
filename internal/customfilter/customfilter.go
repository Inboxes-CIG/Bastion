package customfilter

import (
	"fmt"
	"hash/fnv"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/inboxes-cig/bastion/internal/db"
)

type compiledRule struct {
	rule   db.CustomFilter
	uaRe   *regexp.Regexp
	pathRe *regexp.Regexp
}

// Set is an immutable, compiled list of custom filters.
type Set struct {
	rules []compiledRule
}

// Compile validates and compiles all enabled rules. Regexes are compiled once
// and reused; invalid regexes are rejected.
func Compile(rules []db.CustomFilter) (*Set, error) {
	out := &Set{rules: make([]compiledRule, 0, len(rules))}
	for i, r := range rules {
		if !r.Enabled {
			continue
		}
		if strings.TrimSpace(r.Name) == "" {
			r.Name = "filter-" + strconv.Itoa(i+1)
		}
		action := strings.ToLower(strings.TrimSpace(r.Action))
		if action == "" {
			action = "block"
		}
		if action != "block" && action != "log" {
			return nil, fmt.Errorf("filter %q: action must be block or log", r.Name)
		}
		r.Action = action
		r.Method = strings.ToUpper(strings.TrimSpace(r.Method))
		r.UserAgentMatch = normalizeMatch(r.UserAgentMatch, "contains")
		r.PathMatch = normalizeMatch(r.PathMatch, "contains")

		if r.UserAgentValue == "" && r.PathValue == "" && r.Method == "" {
			return nil, fmt.Errorf("filter %q: at least one condition is required", r.Name)
		}
		cr := compiledRule{rule: r}
		if r.UserAgentValue != "" {
			switch r.UserAgentMatch {
			case "contains":
			case "regex":
				re, err := regexp.Compile(r.UserAgentValue)
				if err != nil {
					return nil, fmt.Errorf("filter %q: user-agent regex: %w", r.Name, err)
				}
				cr.uaRe = re
			default:
				return nil, fmt.Errorf("filter %q: invalid user-agent match", r.Name)
			}
		}
		if r.PathValue != "" {
			switch r.PathMatch {
			case "contains", "prefix":
			case "regex":
				re, err := regexp.Compile(r.PathValue)
				if err != nil {
					return nil, fmt.Errorf("filter %q: path regex: %w", r.Name, err)
				}
				cr.pathRe = re
			default:
				return nil, fmt.Errorf("filter %q: invalid path match", r.Name)
			}
		}
		out.rules = append(out.rules, cr)
	}
	return out, nil
}

func normalizeMatch(v, def string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	if v == "" {
		return def
	}
	return v
}

// Validate compiles the rules and discards the result.
func Validate(rules []db.CustomFilter) error {
	_, err := Compile(rules)
	return err
}

// Match returns the first matching rule.
func (s *Set) Match(ua, path, method string) (db.CustomFilter, bool) {
	if s == nil {
		return db.CustomFilter{}, false
	}
	for _, cr := range s.rules {
		if cr.matches(ua, path, method) {
			return cr.rule, true
		}
	}
	return db.CustomFilter{}, false
}

func (cr compiledRule) matches(ua, path, method string) bool {
	r := cr.rule
	if r.Method != "" && !strings.EqualFold(r.Method, method) {
		return false
	}
	if r.UserAgentValue != "" {
		switch r.UserAgentMatch {
		case "contains":
			if !strings.Contains(strings.ToLower(ua), strings.ToLower(r.UserAgentValue)) {
				return false
			}
		case "regex":
			if cr.uaRe == nil || !cr.uaRe.MatchString(ua) {
				return false
			}
		}
	}
	if r.PathValue != "" {
		switch r.PathMatch {
		case "contains":
			if !strings.Contains(path, r.PathValue) {
				return false
			}
		case "prefix":
			if !strings.HasPrefix(path, r.PathValue) {
				return false
			}
		case "regex":
			if cr.pathRe == nil || !cr.pathRe.MatchString(path) {
				return false
			}
		}
	}
	return true
}

// Fingerprint is used as a cache key for compiled rule sets.
func Fingerprint(rules []db.CustomFilter) string {
	h := fnv.New64a()
	for _, r := range rules {
		_, _ = h.Write([]byte(r.Name))
		_, _ = h.Write([]byte{0})
		_, _ = h.Write([]byte(r.Action))
		_, _ = h.Write([]byte{0})
		_, _ = h.Write([]byte(r.UserAgentMatch))
		_, _ = h.Write([]byte{0})
		_, _ = h.Write([]byte(r.UserAgentValue))
		_, _ = h.Write([]byte{0})
		_, _ = h.Write([]byte(r.PathMatch))
		_, _ = h.Write([]byte{0})
		_, _ = h.Write([]byte(r.PathValue))
		_, _ = h.Write([]byte{0})
		_, _ = h.Write([]byte(r.Method))
		_, _ = h.Write([]byte{0})
		if r.Enabled {
			_, _ = h.Write([]byte{1})
		} else {
			_, _ = h.Write([]byte{0})
		}
	}
	return strconv.FormatUint(h.Sum64(), 16)
}

// Cache keeps compiled rule sets. Keys change automatically when rules change.
type Cache struct {
	mu   sync.Mutex
	sets map[string]*Set
}

func NewCache() *Cache {
	return &Cache{sets: map[string]*Set{}}
}

func (c *Cache) Get(rules []db.CustomFilter) *Set {
	if c == nil || len(rules) == 0 {
		return nil
	}
	key := Fingerprint(rules)
	c.mu.Lock()
	if s := c.sets[key]; s != nil {
		c.mu.Unlock()
		return s
	}
	c.mu.Unlock()
	s, err := Compile(rules)
	if err != nil {
		return nil
	}
	c.mu.Lock()
	if len(c.sets) > 256 {
		c.sets = map[string]*Set{}
	}
	c.sets[key] = s
	c.mu.Unlock()
	return s
}
