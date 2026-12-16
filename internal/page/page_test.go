package page

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func sample(t testing.TB, name string) Page {
	t.Helper()
	html, err := os.ReadFile("testdata/" + name + ".html")
	if err != nil {
		t.Fatal(err)
	}
	p, err := Extract("https://example.com/docs/a/", html)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func textOf(p Page) string {
	var b strings.Builder
	for _, block := range p.Blocks {
		b.WriteString(block.Text + "\n")
	}
	return b.String()
}

func TestExtractDropsNavigation(t *testing.T) {
	for _, c := range []struct{ file, title, keeps string }{
		{"go", "Effective Go", "it has unusual properties that make effective Go programs"},
		{"k8s", "Resource Management for Pods and Containers", "you can optionally specify how much of each resource"},
		{"pg", "13.1. Introduction", "Multiversion Concurrency Control"},
		{"py", "Coroutines and tasks", "async/await syntax is the preferred way"},
		{"rust", "What Is Ownership?", "manages memory"},
	} {
		p := sample(t, c.file)
		if p.Title != c.title {
			t.Errorf("%s: title %q, want %q", c.file, p.Title, c.title)
		}
		text := textOf(p)
		if !strings.Contains(strings.Join(strings.Fields(text), " "), c.keeps) {
			t.Errorf("%s: lost %q from %.300q", c.file, c.keeps, text)
		}
		for _, menu := range []string{"Skip to main content", "Skip to Main Content", "Submit correction", "googletagmanager", "Donate", "Table of Contents", "Keyboard shortcuts", "Case Studies", "¶", "cookie"} {
			if strings.Contains(text, menu) {
				t.Errorf("%s: kept menu text %q", c.file, menu)
			}
		}
		if first := p.Blocks[0].Text; first == "Documentation" || first == "Home" {
			t.Errorf("%s: kept the breadcrumb menu", c.file)
		}
		if len(p.Links) == 0 {
			t.Errorf("%s: no links, but menus are how the crawler finds pages", c.file)
		}
	}
}

func words(n int, w string) string { return strings.TrimSpace(strings.Repeat(w+" ", n)) }

func extract(t testing.TB, body string) Page {
	t.Helper()
	p, err := Extract("https://example.com/", []byte("<html><head><title>T</title></head><body><main>"+body+"</main></body></html>"))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestHeadingPathIsKept(t *testing.T) {
	p := extract(t, "<h1>Resource Management</h1><p>Intro text.</p><h2>Units</h2><p>One.</p><h2>Requests and limits<a href='#x'>#</a></h2><p>"+words(10, "Two.")+"</p>")
	got := Passages(p, 200)
	last := got[len(got)-1]
	if fmt.Sprint(last.Headings) != "[Resource Management Requests and limits]" || last.Title != "Resource Management" {
		t.Fatalf("got %q under %q", last.Headings, last.Title)
	}
}

func TestCodeBlocksStayWhole(t *testing.T) {
	lines := func(n int) string { return strings.Repeat("a b c d e f g h i j\n", n/10) }
	whole := Passages(extract(t, "<h1>T</h1><p>Run this:</p><pre>"+lines(350)+"</pre><p>"+words(150, "after.")+"</p>"), 200)
	if n := strings.Count(whole[0].Text, "a b c d e f g h i j\n"); n != 35 {
		t.Errorf("a 350-word code block was split: %d of 35 lines", n)
	}
	if !strings.HasPrefix(whole[0].Text, "Run this:") {
		t.Errorf("the code lost its introduction: %.60q", whole[0].Text)
	}
	split := Passages(extract(t, "<h1>T</h1><pre>"+lines(500)+"</pre>"), 200)
	if len(split) != 2 {
		t.Fatalf("a 500-word code block gave %d passages, want 2", len(split))
	}
	total := 0
	for _, s := range split {
		total += strings.Count(s.Text, "a b c d e f g h i j")
		if strings.Count(s.Text, "```") != 2 {
			t.Errorf("code is not marked: %.60q", s.Text)
		}
	}
	if total != 50 {
		t.Errorf("lines were cut: %d of 50 are whole", total)
	}
}

func TestPassageSize(t *testing.T) {
	var paragraphs string
	for i := range 40 {
		paragraphs += "<p>" + words(7+i%23, "word") + ". " + words(5+i%11, "more") + ".</p>"
	}
	for _, body := range []string{paragraphs, "<p>" + words(1000, "unbroken") + "</p>", "<p>" + words(210, "a") + ". " + words(60, "b") + ".</p>"} {
		for i, s := range Passages(extract(t, "<h1>T</h1>"+body), 200) {
			if n := len(strings.Fields(s.Text)); n < 80 || n > 260 {
				t.Errorf("passage %d has %d words", i, n)
			}
		}
	}
	if got := Passages(extract(t, "<h1>T</h1><p>A short page still becomes one whole passage.</p>"), 200); len(got) != 1 || got[0].Text != "A short page still becomes one whole passage." {
		t.Errorf("a short section should stay as it is: %+v", got)
	}
}

func TestTablesKeepCellsApart(t *testing.T) {
	p := extract(t, "<h1>T</h1><table><tr><th>Field</th><th>Type</th></tr><tr><td>cpu</td><td>string</td></tr></table>")
	if text := textOf(p); !strings.Contains(text, "Field | Type") || !strings.Contains(text, "cpu | string") {
		t.Errorf("got %q", text)
	}
}

func TestCanonicalAndLinks(t *testing.T) {
	p, err := Extract("https://example.com/a/b.html", []byte(`<head><link rel="canonical" href="/a/c.html"></head><body><nav><a href="x.html">x</a></nav><main><h1>T</h1>hi <a href="/y">y</a></main></body>`))
	if err != nil {
		t.Fatal(err)
	}
	if p.Canonical != "https://example.com/a/c.html" || fmt.Sprint(p.Links) != "[https://example.com/a/x.html https://example.com/y]" {
		t.Errorf("got %q and %q", p.Canonical, p.Links)
	}
}

func FuzzExtract(f *testing.F) {
	f.Add([]byte("<main><h1>T</h1><pre>x</pre><table><td>"))
	f.Add([]byte("<h6><h1><p><pre>\xff"))
	f.Fuzz(func(t *testing.T, html []byte) {
		p, err := Extract("https://example.com/", html)
		if err == nil {
			Passages(p, 200)
		}
	})
}

func TestPageFurnitureIsLeftOut(t *testing.T) {
	p, err := Extract("https://example.com/a", []byte(`<main>
		<h1 class="small"><a href="/blog/">The Blog</a></h1>
		<h1><a class="header" href="#real">Real title</a></h1>
		<div class="rule"><a href="#r">[statement.syntax]</a></div>
		<div class="tests-popup">Tests with this rule:</div>
		<p>The text.</p>
		<p><b>Next article: </b><a href="/b">B</a><br><b>Previous article: </b><a href="/c">C</a><br><b><a href="/all">Blog Index</a></b></p>
		<div id="pre-footer"><h2>Feedback</h2><p>Thanks for the feedback.</p></div>
		<div class="td-page-meta__lastmod">Last modified today</div></main>`))
	if err != nil || p.Title != "Real title" || len(p.Blocks) != 1 || p.Blocks[0].Text != "The text." {
		t.Errorf("%q %+v %v", p.Title, p.Blocks, err)
	}
	if len(p.Links) != 6 {
		t.Errorf("links should still be followed: %v", p.Links)
	}
}

func TestScrapsAreNotPassages(t *testing.T) {
	p := Page{Title: "T", Blocks: []Block{
		{Headings: []string{"T", "Intro"}, Text: "Just use the download steps."},
		{Headings: []string{"T", "Run"}, Text: "go test ./...", Code: true},
		{Headings: []string{"T", "Flag"}, Text: "Flag declarations now panic if a name is not valid."},
		{Headings: []string{"T", "What's next"}, Text: "Learn more about labels, selectors, nodes, pods, services and other things."},
	}}
	got := Passages(p, 200)
	if len(got) != 2 || got[0].Headings[1] != "Run" || got[1].Headings[1] != "Flag" {
		t.Errorf("got %+v", got)
	}
}
