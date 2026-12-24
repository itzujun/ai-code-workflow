package giturl

import (
	"errors"
	"testing"
)

func TestParseValid(t *testing.T) {
	const canonical = "github.com/acme/web.app"
	cases := map[string]string{
		"https://github.com/Acme/Web.App":        "https://github.com/Acme/Web.App.git",
		" https://github.com/Acme/Web.App.git/ ": "https://github.com/Acme/Web.App.git",
		"https://GitHub.com/Acme/Web.App.git":    "https://github.com/Acme/Web.App.git",
		"git@github.com:Acme/Web.App.git":        "git@github.com:Acme/Web.App.git",
		"ssh://git@github.com/Acme/Web.App.git":  "git@github.com:Acme/Web.App.git",
	}
	for in, wantURL := range cases {
		got, err := Parse(in)
		if err != nil {
			t.Fatalf("Parse(%q): %v", in, err)
		}
		if got.Canonical != canonical || got.URL != wantURL {
			t.Errorf("Parse(%q) = %+v", in, got)
		}
	}
}

func TestParseRejects(t *testing.T) {
	cases := map[string]error{
		"":                                    ErrInvalid,
		"not a url":                           ErrInvalid,
		"http://github.com/a/b":               ErrInvalid,
		"file:///tmp/repo":                    ErrInvalid,
		"ext::sh -c whoami":                   ErrInvalid,
		"--upload-pack=whoami":                ErrInvalid,
		"https://github.com/a":                ErrInvalid,
		"https://github.com/a/b/tree/main":    ErrInvalid,
		"https://github.com/a/..":             ErrInvalid,
		"https://github.com/a/b?x=1":          ErrInvalid,
		"https://token@github.com/a/b":        ErrCredentials,
		"https://user:pw@github.com/a/b":      ErrCredentials,
		"ssh://git:pw@github.com/a/b":         ErrCredentials,
		"https://gitlab.com/a/b":              ErrHost,
		"https://github.com.evil.example/a/b": ErrHost,
		"git@gitlab.com:a/b.git":              ErrHost,
	}
	for in, want := range cases {
		if _, err := Parse(in); !errors.Is(err, want) {
			t.Errorf("Parse(%q) error = %v, want %v", in, err, want)
		}
	}
}
