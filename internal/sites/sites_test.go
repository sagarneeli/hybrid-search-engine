package sites

import "testing"

func TestFind(t *testing.T) {
	for address, want := range map[string]string{
		"https://go.dev/doc/effective_go":               "go",
		"https://go.dev/play/":                          "",
		"https://kubernetes.io/fr/docs/home/":           "",
		"https://www.postgresql.org/docs/17/index.html": "",
		"https://docs.python.org/3/library/os.html":     "python",
		"https://docs.python.org/3/genindex-A.html":     "",
		"https://doc.rust-lang.org/book/print.html":     "",
		"https://go.dev.example.com/doc/":               "",
		"https://kubernetes.io/docs/concepts/_print/":   "",
		"https://go.dev/doc/codewalk/?fileprint=x.go":   "",
		"ftp://go.dev/doc/":                             "",
	} {
		s, ok := Find(All, address)
		if s.ID != want || ok != (want != "") {
			t.Errorf("%s: got %q", address, s.ID)
		}
	}
	for _, s := range All {
		for _, seed := range s.Seeds {
			if found, _ := Find(All, seed); found.ID != s.ID {
				t.Errorf("%s: its own start page %s is out of scope", s.ID, seed)
			}
		}
	}
}
