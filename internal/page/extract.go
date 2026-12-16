// Package page turns a documentation page into headings, text and passages.
package page

import (
	"bytes"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

type Page struct {
	URL       string   `json:"url"`
	Canonical string   `json:"canonical,omitempty"`
	Title     string   `json:"title"`
	Blocks    []Block  `json:"blocks"`
	Links     []string `json:"-"`
}

// Block is a paragraph, list item, table row or code sample under its headings.
type Block struct {
	Headings []string `json:"headings,omitempty"`
	Text     string   `json:"text"`
	Code     bool     `json:"code,omitempty"`
}

// Extract reads the main content. Links come from the whole page, because menus lead to other pages.
func Extract(pageURL string, body []byte) (Page, error) {
	base, err := url.Parse(pageURL)
	if err != nil {
		return Page{}, err
	}
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return Page{}, err
	}
	r := reader{page: Page{URL: pageURL}}
	r.head(doc, base)
	main := mainContent(doc)
	r.walk(main)
	r.flush()
	if r.page.Title == "" {
		r.page.Title = r.documentTitle
	}
	return r.page, nil
}

type reader struct {
	page          Page
	documentTitle string
	headings      [6]string
	text          strings.Builder
}

func (r *reader) head(n *html.Node, base *url.URL) {
	for d := range n.Descendants() {
		if d.Type != html.ElementNode {
			continue
		}
		switch d.DataAtom {
		case atom.Title:
			if r.documentTitle == "" {
				r.documentTitle = clean(textIn(d))
			}
		case atom.Link:
			if strings.EqualFold(attr(d, "rel"), "canonical") {
				r.page.Canonical = resolve(base, attr(d, "href"))
			}
		case atom.A:
			if link := resolve(base, attr(d, "href")); link != "" {
				r.page.Links = append(r.page.Links, link)
			}
		}
	}
}

func resolve(base *url.URL, href string) string {
	if href == "" {
		return ""
	}
	u, err := base.Parse(strings.TrimSpace(href))
	if err != nil || u.Host == "" {
		return ""
	}
	return u.String()
}

// mainContent finds the best container, from the most specific to the whole page.
func mainContent(doc *html.Node) *html.Node {
	rules := []func(*html.Node) bool{
		func(n *html.Node) bool { return attr(n, "id") == "docContent" },
		func(n *html.Node) bool { return hasClass(n, "td-content") },
		func(n *html.Node) bool { return attr(n, "role") == "main" },
		func(n *html.Node) bool { return n.DataAtom == atom.Main },
		func(n *html.Node) bool { return n.DataAtom == atom.Body },
	}
	for _, matches := range rules {
		for n := range doc.Descendants() {
			if n.Type == html.ElementNode && matches(n) {
				return n
			}
		}
	}
	return doc
}

var skippedTags = []atom.Atom{
	atom.Script, atom.Style, atom.Nav, atom.Footer, atom.Aside, atom.Button, atom.Svg,
	atom.Noscript, atom.Form, atom.Template, atom.Iframe, atom.Select, atom.Dialog,
}

// Menus and page tools that sit inside the main content of the sites we read.
var skippedClasses = []string{
	"navheader", "navfooter", "SiteBreadcrumb", "breadcrumb", "TOC", "toc", "headerlink", "id_link", "anchor",
	"screen-reader-only", "visually-hidden", "boring", "pre-footer", "td-page-meta__lastmod", "rule", "tests-popup",
}

func skipped(n *html.Node) bool {
	if slices.Contains(skippedTags, n.DataAtom) || attr(n, "hidden") == "hidden" || attr(n, "role") == "navigation" || attr(n, "id") == "pre-footer" || isBanner(n) {
		return true
	}
	return slices.ContainsFunc(skippedClasses, func(c string) bool { return hasClass(n, c) })
}

// isBanner finds a top heading that is only a link to another page, such as a blog's name above each post.
func isBanner(n *html.Node) bool {
	a := n.FirstChild
	return n.DataAtom == atom.H1 && a != nil && a == n.LastChild && a.DataAtom == atom.A && !strings.Contains(attr(a, "href"), "#")
}

func (r *reader) walk(n *html.Node) {
	switch n.Type {
	case html.TextNode:
		r.text.WriteString(n.Data)
		return
	case html.ElementNode:
		if skipped(n) {
			return
		}
	}
	switch n.DataAtom {
	case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
		r.flush()
		r.heading(int(n.Data[1]-'1'), clean(textIn(n)))
		return
	case atom.Pre:
		r.flush()
		r.add(strings.Trim(strings.ReplaceAll(textIn(n), "\r", ""), "\n"), true)
		return
	case atom.Br:
		r.text.WriteByte(' ')
	case atom.Tr:
		r.flush()
		r.row(n)
		return
	}
	block := isBlock(n.DataAtom)
	if block {
		r.flush()
	}
	for c := range n.ChildNodes() {
		r.walk(c)
	}
	if block {
		r.flush()
	}
}

func isBlock(a atom.Atom) bool {
	switch a {
	case atom.P, atom.Div, atom.Section, atom.Article, atom.Header, atom.Main, atom.Li, atom.Ul, atom.Ol,
		atom.Dl, atom.Dt, atom.Dd, atom.Table, atom.Blockquote, atom.Figure, atom.Figcaption, atom.Details, atom.Summary:
		return true
	}
	return false
}

func (r *reader) row(tr *html.Node) {
	var cells []string
	for c := range tr.ChildNodes() {
		if c.DataAtom == atom.Td || c.DataAtom == atom.Th {
			if text := clean(textIn(c)); text != "" {
				cells = append(cells, text)
			}
		}
	}
	r.add(strings.Join(cells, " | "), false)
}

func (r *reader) heading(level int, text string) {
	if text == "" {
		return
	}
	if r.page.Title == "" {
		r.page.Title = text
	}
	r.headings[level] = text
	clear(r.headings[level+1:])
}

func (r *reader) flush() {
	r.add(clean(r.text.String()), false)
	r.text.Reset()
}

func (r *reader) add(text string, code bool) {
	if strings.TrimSpace(text) == "" || strings.HasSuffix(text, " Blog Index") {
		return
	}
	var path []string
	for _, h := range r.headings {
		if h != "" {
			path = append(path, h)
		}
	}
	r.page.Blocks = append(r.page.Blocks, Block{Headings: path, Text: text, Code: code})
}

// textIn keeps spacing as written, so code stays readable.
func textIn(n *html.Node) string {
	var b strings.Builder
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
			return
		}
		for c := range n.ChildNodes() {
			if c.Type == html.ElementNode && (skipped(c) || isPermalink(c)) {
				continue
			}
			if c.DataAtom == atom.Br {
				b.WriteByte('\n')
			}
			visit(c)
			if isBlock(c.DataAtom) {
				b.WriteByte(' ')
			}
		}
	}
	visit(n)
	return b.String()
}

// isPermalink finds the "#" and "¶" links beside headings.
func isPermalink(n *html.Node) bool {
	if n.DataAtom != atom.A || n.FirstChild == nil || n.FirstChild != n.LastChild {
		return false
	}
	text := strings.TrimSpace(n.FirstChild.Data)
	return text == "#" || text == "¶"
}

var spaces = regexp.MustCompile(`[\s\x{00a0}\x{200b}]+`)

func clean(s string) string {
	return strings.TrimSpace(spaces.ReplaceAllString(strings.ToValidUTF8(s, ""), " "))
}

func attr(n *html.Node, name string) string {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}

func hasClass(n *html.Node, class string) bool {
	return slices.Contains(strings.Fields(attr(n, "class")), class)
}
