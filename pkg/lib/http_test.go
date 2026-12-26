package lib

import (
	"net/http/httptest"
	"testing"
)

// The client IP is read as the Node.js gateway reads it.
func TestGetClientIP(t *testing.T) {
	tests := []struct {
		realIP, xff, remote, want string
	}{
		{"10.0.0.1", "10.0.0.2, 10.0.0.3", "10.0.0.4:5000", "10.0.0.1"},
		{"", "10.0.0.2, 10.0.0.3", "10.0.0.4:5000", "10.0.0.2"},
		{"", " 10.0.0.2,10.0.0.3", "10.0.0.4:5000", " 10.0.0.2"},
		{"", "", "10.0.0.4:5000", "10.0.0.4"},
		{"::ffff:10.0.0.5", "", "10.0.0.4:5000", "10.0.0.5"},
		{"", "", "[::ffff:10.0.0.6]:5000", "10.0.0.6"},
	}
	for _, tt := range tests {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = tt.remote
		if tt.realIP != "" {
			r.Header.Set("X-Real-IP", tt.realIP)
		}
		if tt.xff != "" {
			r.Header.Set("X-Forwarded-For", tt.xff)
		}
		if got := GetClientIP(r); got != tt.want {
			t.Errorf("GetClientIP(%+v) = %q, want %q", tt, got, tt.want)
		}
	}
}

// Repeated header lines are read as Node.js joins them, with ", ": X-Real-IP is used joined, as
// is; X-Forwarded-For gives its first entry.
func TestGetClientIPRepeatedLines(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "10.0.0.4:5000"
	r.Header.Add("X-Real-IP", "192.0.2.10")
	r.Header.Add("X-Real-IP", "192.0.2.11")
	r.Header.Add("X-Forwarded-For", "192.0.2.20")
	if got := GetClientIP(r); got != "192.0.2.10, 192.0.2.11" {
		t.Errorf("two X-Real-IP lines: %q", got)
	}

	r = httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "10.0.0.4:5000"
	r.Header.Add("X-Forwarded-For", "192.0.2.20")
	r.Header.Add("X-Forwarded-For", "192.0.2.21, 192.0.2.22")
	if got := GetClientIP(r); got != "192.0.2.20" {
		t.Errorf("two X-Forwarded-For lines: %q", got)
	}

	r = httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "10.0.0.4:5000"
	r.Header.Add("X-Forwarded-For", "")
	r.Header.Add("X-Forwarded-For", "192.0.2.21")
	if got := GetClientIP(r); got != "10.0.0.4" {
		t.Errorf("an empty first X-Forwarded-For line: %q", got)
	}
}
