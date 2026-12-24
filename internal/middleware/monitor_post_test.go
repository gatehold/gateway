package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

func observedMonitor() (*Monitor, *observer.ObservedLogs) {
	core, logs := observer.New(zapcore.DebugLevel)
	mo := NewMonitor(nil, nil, zap.New(core))
	return mo, logs
}

func errorLines(logs *observer.ObservedLogs) []string {
	var out []string
	for _, e := range logs.All() {
		if e.Level == zapcore.ErrorLevel {
			out = append(out, e.Message)
		}
	}
	return out
}

// soamonitor answering with a status, and a closed port.
func soamonitorAt(t *testing.T, status int) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"result":false}`))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func closedURL(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()
	return url
}

func TestMonitorBatchFailureLogged(t *testing.T) {
	items := []interface{}{map[string]interface{}{"name": "a"}, map[string]interface{}{"name": "b"}}
	for _, c := range []struct {
		name, url, want string
	}{
		{"refused", soamonitorAt(t, 500), "Monitor buffer flush failed, 2 items lost: Status Code: 500"},
		{"unreachable", closedURL(t), "Monitor buffer flush failed, 2 items lost: "},
	} {
		mo, logs := observedMonitor()
		mo.sendBatch(c.url+"/monitor/items", items)
		lines := errorLines(logs)
		if len(lines) != 1 || !strings.HasPrefix(lines[0], c.want) {
			t.Errorf("%s: %q", c.name, lines)
		}
	}
	mo, logs := observedMonitor()
	mo.sendBatch(soamonitorAt(t, 200)+"/monitor/items", items)
	if lines := errorLines(logs); len(lines) != 0 {
		t.Errorf("stored: %q", lines)
	}
}

func TestMonitorSingleFailureRateLimited(t *testing.T) {
	mo, logs := observedMonitor()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	mo.singleFails.now = func() time.Time { return now }
	refused := soamonitorAt(t, 500) + "/monitor/item"
	doc := object{{key: "name", value: "a"}}
	for i := 0; i < 5; i++ {
		mo.sendOne(refused, doc, "")
	}
	lines := errorLines(logs)
	if len(lines) != 1 || lines[0] != "Unable register monitor: Status Code: 500" {
		t.Fatalf("first minute: %q", lines)
	}
	// a minute later: one line with the count of the failures not logged
	now = now.Add(time.Minute)
	mo.sendOne(closedURL(t)+"/monitor/item", doc, "")
	lines = errorLines(logs)
	if len(lines) != 2 || !strings.HasPrefix(lines[1], "Unable register monitor: ") || !strings.HasSuffix(lines[1], "(4 more failures not logged in the last minute)") {
		t.Fatalf("next minute: %q", lines)
	}
	now = now.Add(2 * time.Minute)
	mo.sendOne(soamonitorAt(t, 200)+"/monitor/item", doc, "")
	if lines = errorLines(logs); len(lines) != 2 {
		t.Fatalf("stored: %q", lines)
	}
}
