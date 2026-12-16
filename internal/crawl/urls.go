package crawl

import (
	"net/url"
	"path"
	"slices"
	"strings"
)

var notPages = []string{
	".pdf", ".zip", ".gz", ".tgz", ".bz2", ".xz", ".tar", ".png", ".jpg", ".jpeg", ".gif", ".svg", ".webp", ".ico",
	".css", ".js", ".json", ".yaml", ".yml", ".xml", ".txt", ".md", ".go", ".py", ".rs", ".epub", ".mp4", ".webm", ".rss", ".atom",
}

// Normalize gives one address to links that lead to the same page.
func Normalize(base, href string) (string, bool) {
	b, err := url.Parse(base)
	if err != nil {
		return "", false
	}
	u, err := b.Parse(strings.TrimSpace(href))
	if err != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http" {
		return "", false
	}
	if slices.Contains(notPages, strings.ToLower(path.Ext(u.Path))) {
		return "", false
	}
	u.Fragment, u.RawFragment, u.User = "", "", nil
	u.Host = strings.ToLower(u.Host)
	if port := u.Port(); u.Scheme == "https" && port == "443" || u.Scheme == "http" && port == "80" {
		u.Host = u.Hostname()
	}
	if u.Path == "" {
		u.Path = "/"
	}
	if u.RawQuery != "" {
		query := u.Query()
		for name := range query {
			if strings.HasPrefix(name, "utm_") || name == "gclid" || name == "fbclid" {
				query.Del(name)
			}
		}
		u.RawQuery = query.Encode()
	}
	u.ForceQuery = false
	return u.String(), true
}
