package middleware

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestLogErrStripsQueries(t *testing.T) {
	secrets := []string{"made-up-at", "made-up-ak", "made-up-key", "made-up-ext", "made-up-tok"}
	q := "access_token=made-up-at&access_key=made-up-ak&key=made-up-key&extKey=made-up-ext&token=made-up-tok"

	ue := &url.Error{Op: "Get", URL: "http://127.0.0.1:1/x?" + q, Err: errors.New("connection refused")}
	if got := logErr(ue); got != `Get "http://127.0.0.1:1/x?…": connection refused` {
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
	if !strings.Contains(got, "/x?…") {
		t.Errorf("build error: %q", got)
	}
	if got := logErr(errors.New("dial tcp 127.0.0.1:1: connect: connection refused")); got != "dial tcp 127.0.0.1:1: connect: connection refused" {
		t.Errorf("no query: %q", got)
	}
	if logErr(nil) != "" {
		t.Error("nil")
	}
}
