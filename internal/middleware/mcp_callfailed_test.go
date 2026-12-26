package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// The agent's text for a failed call names no host:port and no query string.
func TestMCPCallFailedText(t *testing.T) {
	m := &MCP{client: &http.Client{}}
	call := func(uri string) string {
		t.Helper()
		_, err := m.request(context.Background(), uri, http.MethodGet, nil, nil, 5*time.Second)
		if err == nil {
			t.Fatalf("%s: want an error", uri)
		}
		return mcpCallFailed(err)
	}
	clean := func(name, got, want string) {
		t.Helper()
		if got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
		if strings.Contains(got, "127.0.0.1") || strings.Contains(got, "made-up-at") {
			t.Errorf("%s: carries the host or the query: %q", name, got)
		}
	}

	clean("refused", call("http://127.0.0.1:1/svc/v1/x?access_token=made-up-at"), "The call failed: the service did not answer")

	cut := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "100")
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte("short"))
	}))
	defer cut.Close()
	clean("cut answer", call(cut.URL+"/svc/v1/x?access_token=made-up-at"), "The call failed: the service answered HTTP 502 but its answer could not be read")

	big := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("x", mcpMaxResponse+1)))
	}))
	defer big.Close()
	clean("too large", call(big.URL+"/svc/v1/x?access_token=made-up-at"), "The call failed: the service answered HTTP 200 but its answer could not be read")

	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer slow.Close()
	_, err := m.request(context.Background(), slow.URL+"/svc/v1/x?access_token=made-up-at", http.MethodGet, nil, nil, 100*time.Millisecond)
	clean("timeout", mcpCallFailed(err), "The call failed: Request timed out")
}
