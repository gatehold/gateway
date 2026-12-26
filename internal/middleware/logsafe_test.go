package middleware

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestLogErrStripsQueries(t *testing.T) {
	secrets := []string{"made-up-at", "made-up-ak", "made-up-key", "made-up-ext", "made-up-tok"}
	q := "access_token=made-up-at&access_key=made-up-ak&key=made-up-key&extKey=made-up-ext&token=made-up-tok"

	ue := &url.Error{Op: "Get", URL: "http://127.0.0.1:1/x?" + q, Err: errors.New("connection refused")}
	if got := logErr(ue); got != `Get "http://127.0.0.1:1/x": connection refused` {
		t.Errorf("url.Error: %q", got)
	}
	_, err := http.NewRequest("GET", "http://bad host:4000/x?"+q, nil)
	if err == nil {
		t.Fatal("want a build error")
	}
	got := logErr(err)
	for _, s := range secrets {
		if strings.Contains(got, s) {
			t.Errorf("build error keeps %s: %q", s, got)
		}
	}
	if !strings.Contains(got, "bad host:4000/x") {
		t.Errorf("build error: %q", got)
	}
	if got := logErr(errors.New("dial tcp 127.0.0.1:1: connect: connection refused")); got != "dial tcp 127.0.0.1:1: connect: connection refused" {
		t.Errorf("no query: %q", got)
	}
	if logErr(nil) != "" {
		t.Error("nil")
	}
}

// logErr formats a url.Error from a copy of its URL without query, fragment or userinfo, so
// nothing in them reaches the log, whatever characters they hold.
func TestLogErrStructural(t *testing.T) {
	refused := errors.New("connection refused")
	cases := []struct {
		name string
		err  error
		want string
	}{
		{"a quote in the query", &url.Error{Op: "Get", URL: `http://127.0.0.1:1/x?a="&token=made-up-tok`, Err: refused},
			`Get "http://127.0.0.1:1/x": connection refused`},
		{"userinfo and a fragment", &url.Error{Op: "Get", URL: "http://user:made-up-pass@127.0.0.1:1/x#made-up-frag", Err: refused},
			`Get "http://127.0.0.1:1/x": connection refused`},
		{"a token in the query", &url.Error{Op: "Post", URL: "http://127.0.0.1:1/svc/x?access_token=made-up-tok&key=made-up-key", Err: refused},
			`Post "http://127.0.0.1:1/svc/x": connection refused`},
		{"a space in the query", &url.Error{Op: "Get", URL: "http://127.0.0.1:1/x?a=b c&token=made-up-tok", Err: refused},
			`Get "http://127.0.0.1:1/x": connection refused`},
		{"wrapped", fmt.Errorf("proxy: %w", &url.Error{Op: "Get", URL: "http://user:made-up-pass@127.0.0.1:1/x?token=made-up-tok", Err: refused}),
			`proxy: Get "http://127.0.0.1:1/x": connection refused`},
		{"not a url.Error, quoted", errors.New(`call "http://user:made-up-pass@h/x?a=\"&token=made-up-tok" failed`),
			`call "http://h/x?…" failed`},
		{"not a url.Error, unquoted", errors.New("dial http://h/x?a=b&token=made-up-tok then"),
			"dial http://h/x?… then"},
	}
	for _, c := range cases {
		if got := logErr(c.err); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}

	// a URL that does not parse: the request-build error of a bad host
	_, err := http.NewRequest("GET", `http://user:made-up-pass@bad host:4000/x?a="&token=made-up-tok#made-up-frag`, nil)
	if err == nil {
		t.Fatal("want a build error")
	}
	got := logErr(err)
	for _, s := range []string{"made-up", "user:"} {
		if strings.Contains(got, s) {
			t.Errorf("unparsable URL keeps %q: %q", s, got)
		}
	}
	if !strings.Contains(got, "bad host:4000/x") {
		t.Errorf("unparsable URL: %q", got)
	}
}
