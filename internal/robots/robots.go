// Package robots reads robots.txt files as RFC 9309 describes.
package robots

import (
	"bytes"
	"strconv"
	"strings"
	"time"
)

type Rules struct {
	rules []rule
	delay time.Duration
}

type rule struct {
	pattern string
	allow   bool
}

// Parse returns the rules for one crawler, or the general rules if it has none of its own.
func Parse(body []byte, agent string) Rules {
	var own, general Rules
	var found, inOwn, inGeneral, reading bool
	for line := range strings.Lines(string(bytes.TrimPrefix(body, []byte("\xef\xbb\xbf")))) {
		line, _, _ = strings.Cut(line, "#")
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key, value = strings.ToLower(strings.TrimSpace(key)), strings.TrimSpace(value)
		if key == "user-agent" {
			if reading {
				inOwn, inGeneral, reading = false, false, false
			}
			name, _, _ := strings.Cut(value, "/")
			if strings.EqualFold(name, agent) {
				inOwn, found = true, true
			}
			inGeneral = inGeneral || value == "*"
			continue
		}
		if key != "allow" && key != "disallow" && key != "crawl-delay" {
			continue
		}
		reading = true
		if inOwn {
			own.add(key, value)
		}
		if inGeneral {
			general.add(key, value)
		}
	}
	if found {
		return own
	}
	return general
}

func (r *Rules) add(key, value string) {
	if key == "crawl-delay" {
		if seconds, err := strconv.ParseFloat(value, 64); err == nil && seconds > 0 && seconds < 3600 {
			r.delay = max(r.delay, time.Duration(seconds*float64(time.Second)))
		}
		return
	}
	// An empty rule restricts nothing.
	if value != "" {
		r.rules = append(r.rules, rule{normal(value), key == "allow"})
	}
}

// Delay is the wait this site asks for between requests.
func (r Rules) Delay() time.Duration { return r.delay }

// Allowed applies the longest matching rule. Allow wins a tie.
func (r Rules) Allowed(path string) bool {
	path = normal(path)
	longest, allowed := -1, true
	for _, rule := range r.rules {
		n := len(rule.pattern)
		if n < longest || !matches(rule.pattern, path) {
			continue
		}
		if n > longest {
			longest, allowed = n, rule.allow
		} else {
			allowed = allowed || rule.allow
		}
	}
	return allowed
}

// matches looks for each part between stars in order, so its time grows evenly with length.
func matches(pattern, path string) bool {
	pattern, toEnd := strings.CutSuffix(pattern, "$")
	parts := strings.Split(pattern, "*")
	rest, ok := strings.CutPrefix(path, parts[0])
	if !ok {
		return false
	}
	if len(parts) == 1 {
		return !toEnd || rest == ""
	}
	last := len(parts) - 1
	for _, part := range parts[1:last] {
		i := strings.Index(rest, part)
		if i < 0 {
			return false
		}
		rest = rest[i+len(part):]
	}
	if toEnd {
		return strings.HasSuffix(rest, parts[last])
	}
	return strings.Contains(rest, parts[last])
}

// normal decodes letters, digits and - . _ ~ so that /%64ocs equals /docs.
func normal(s string) string {
	if !strings.Contains(s, "%") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) {
			if n, err := strconv.ParseUint(s[i+1:i+3], 16, 8); err == nil {
				if c := byte(n); c == '-' || c == '.' || c == '_' || c == '~' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' {
					b.WriteByte(c)
				} else {
					b.WriteString(strings.ToUpper(s[i : i+3]))
				}
				i += 2
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}
