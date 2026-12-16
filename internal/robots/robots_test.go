package robots

import (
	"strings"
	"testing"
	"time"
)

func TestLongestRuleWins(t *testing.T) {
	r := Parse([]byte("User-agent: *\nDisallow: /docs\nAllow: /docs/current\nDisallow: /*.pdf$\nDisallow: /a*/private\nDisallow: /tie\nAllow: /tie\nDisallow:\n"), "bot")
	for path, want := range map[string]bool{
		"/":                    true,
		"/docs/old":            false,
		"/docs/current/a":      true,
		"/file.pdf":            false,
		"/file.pdf?page=2":     true,
		"/abc/x/private/notes": false,
		"/tie":                 true,
		"/%64ocs/old":          false,
	} {
		if got := r.Allowed(path); got != want {
			t.Errorf("Allowed(%q) = %v", path, got)
		}
	}
}

func TestOurGroupReplacesTheGeneralOne(t *testing.T) {
	file := []byte("\xef\xbb\xbfUser-agent: *\nDisallow: /\n\nUser-Agent: Other\nUser-agent: BOT/2.0 # us\nDisallow: /one\nCrawl-delay: 2.5\n\nUser-agent: bot\nDisallow: /two")
	r := Parse(file, "bot")
	if !r.Allowed("/three") || r.Allowed("/one") || r.Allowed("/two") || r.Delay() != 2500*time.Millisecond {
		t.Errorf("groups for one crawler were not joined: %+v", r)
	}
	if Parse(file, "stranger").Allowed("/three") {
		t.Error("a crawler without its own group must follow the general one")
	}
}

func TestLoneRulesAreIgnored(t *testing.T) {
	r := Parse([]byte("Crawl-delay: 10\nDisallow: /\nUser-agent: *\nDisallow: /x\nCrawl-delay: nonsense"), "bot")
	if !r.Allowed("/a") || r.Delay() != 0 {
		t.Errorf("rules before any crawler name should not count: %+v", r)
	}
}

func FuzzParse(f *testing.F) {
	f.Add([]byte("User-agent: *\nDisallow: /a*b*c$"), "/aXbXc")
	f.Fuzz(func(t *testing.T, file []byte, path string) {
		Parse(file, "bot").Allowed(path)
	})
}

func TestManyStarsStayFast(t *testing.T) {
	r := Parse([]byte("User-agent: *\nDisallow: /"+strings.Repeat("*a", 500)+"$"), "bot")
	start := time.Now()
	r.Allowed("/" + strings.Repeat("a", 5000) + "b")
	if time.Since(start) > time.Second {
		t.Error("a hostile rule took too long")
	}
}
