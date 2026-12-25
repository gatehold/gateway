package lib

import "testing"

func TestPathToRegexp(t *testing.T) {
	tests := []struct {
		route, path string
		match       bool
	}{
		{"/user/:id", "/user/123", true},
		{"/user/:id", "/user/123/", true},
		{"/user/:id", "/user/", false},
		{"/user/:id", "/user/1/2", false},
		{"/hooks/:hookId/:token", "/hooks/a/b", true},
		{"/files/*path", "/files/a/b/c", true},
		{"/item{/:id}", "/item", true},
		{"/item{/:id}", "/item/9", true},
		{"/Exact.path", "/Exact.path", true},
		{"/Exact.path", "/exact.path", false},
		{"/Exact.path", "/ExactXpath", false},
		// a backslash makes the next character literal, as path-to-regexp 8.4.2 does for Node.js
		{`/a/:id/\:b`, "/a/1/:b", true},
		{`/a/:id/\:b`, "/a/1/b", false},
		{`/a/:id/\:b`, `/a/1/\:b`, false},
		{`/a/:id/\:b`, "/a/1/x", false},
		{`/a/:id/x\:y`, "/a/1/x:y", true},
		{`/a/:id/\\:b`, `/a/1/\:b`, true},
		{`/a/:id/\\:b`, `/a/1/\x`, true},
		{`/a/:id/\{x\}`, "/a/1/{x}", true},
		{`/a/:id/\{x\}`, "/a/1/x", false},
		{`/a/:id/\*rest`, "/a/1/*rest", true},
		{`/a/:id/\*rest`, "/a/1/b/c", false},
	}
	for _, tt := range tests {
		re, err := PathToRegexp(tt.route)
		if err != nil {
			t.Fatalf("%s: %v", tt.route, err)
		}
		if got := re.MatchString(tt.path); got != tt.match {
			t.Errorf("%s ~ %s = %v, want %v", tt.route, tt.path, got, tt.match)
		}
	}
}

func TestPathToRegexpTrailingBackslash(t *testing.T) {
	if _, err := PathToRegexp(`/a/:id\`); err == nil {
		t.Error("a trailing backslash compiled")
	}
}
