// Package sites lists the documentation that may be crawled and searched.
package sites

import (
	_ "embed"
	"encoding/json"
	"net/url"
	"slices"
	"strings"
)

type Site struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Host string `json:"host"`
	// Scope lists how approved paths begin, and Exclude what they may not contain.
	Scope   []string `json:"scope"`
	Exclude []string `json:"exclude"`
	Seeds   []string `json:"seeds"`
	// Starts are the pages where a visitor's crawl may begin.
	Starts     []Start `json:"starts"`
	License    string  `json:"license"`
	LicenseURL string  `json:"licenseUrl"`
}

type Start struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

//go:embed sites.json
var file []byte

// All is the approved list.
var All = func() []Site {
	var all []Site
	if err := json.Unmarshal(file, &all); err != nil {
		panic(err)
	}
	return all
}()

// Find returns the site whose approved pages include an address.
func Find(all []Site, address string) (Site, bool) {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" && u.Scheme != "http" {
		return Site{}, false
	}
	for _, s := range all {
		if s.Host == u.Host && matches(s.Scope, u.Path, strings.HasPrefix) && !matches(s.Exclude, u.Path, strings.Contains) {
			return s, true
		}
	}
	return Site{}, false
}

// IsStart says whether a visitor's crawl may begin at an address.
func IsStart(all []Site, address string) bool {
	return slices.ContainsFunc(all, func(s Site) bool {
		return slices.ContainsFunc(s.Starts, func(p Start) bool { return p.URL == address })
	})
}

func matches(list []string, path string, match func(path, part string) bool) bool {
	return slices.ContainsFunc(list, func(part string) bool { return match(path, part) })
}
