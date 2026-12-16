// Package sites lists the documentation that may be crawled and searched.
package sites

import (
	_ "embed"
	"encoding/json"
	"net/url"
	"strings"
)

type Site struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Host       string   `json:"host"`
	Scope      []string `json:"scope"`
	Exclude    []string `json:"exclude"`
	Seeds      []string `json:"seeds"`
	License    string   `json:"license"`
	LicenseURL string   `json:"licenseUrl"`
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
		if s.Host == u.Host && hasPrefix(s.Scope, u.Path) && !hasPrefix(s.Exclude, u.Path) {
			return s, true
		}
	}
	return Site{}, false
}

func hasPrefix(prefixes []string, path string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(path, p) {
			return true
		}
	}
	return false
}
