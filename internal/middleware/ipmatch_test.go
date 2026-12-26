package middleware

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// matchIPPattern decides as the Node.js gateway does, for every IP list entry and client address
// of testdata/ipmatch_node.json, recorded with testdata/ipmatch_node.js from soajs.controller 4.3.42
// (netmask 2.1.1): IPv4 address forms as netmask reads them (short, octal, hexadecimal, an integer),
// dotted masks, IPv6 with zones and IPv4 tails, and an entry of the other family never matching.
func TestMatchIPPatternNodeCorpus(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "ipmatch_node.json"))
	if err != nil {
		t.Fatal(err)
	}
	var corpus struct {
		Entries []string `json:"entries"`
		Clients []string `json:"clients"`
		Match   []string `json:"match"`
	}
	if err := json.Unmarshal(raw, &corpus); err != nil {
		t.Fatal(err)
	}
	if len(corpus.Match) != len(corpus.Entries) {
		t.Fatalf("%d rows for %d entries", len(corpus.Match), len(corpus.Entries))
	}
	pairs := 0
	for i, entry := range corpus.Entries {
		if len(corpus.Match[i]) != len(corpus.Clients) {
			t.Fatalf("row %d: %d values for %d clients", i, len(corpus.Match[i]), len(corpus.Clients))
		}
		for j, client := range corpus.Clients {
			want := corpus.Match[i][j] == '1'
			if got := matchIPPattern(client, entry); got != want {
				t.Errorf("matchIPPattern(%q, %q) = %v, Node.js %v", client, entry, got, want)
			}
			pairs++
		}
	}
	if pairs < 7000 {
		t.Errorf("only %d pairs", pairs)
	}
}

// The forms named in the conformance cases, one by one.
func TestMatchIPPatternForms(t *testing.T) {
	cases := []struct {
		client, entry string
		want          bool
	}{
		{"0:0:0:0:0:ffff:10.1.2.3", "10.0.0.0/8", false},
		{"0:0:0:0:0:ffff:192.0.2.10", "192.0.2.10", false},
		{"100.64.1.9", "::ffff:100.64.1.0/120", false},
		{"::ffff:100.64.1.9", "::ffff:100.64.1.0/120", true},
		{"0xc0.0.2.10", "192.0.2.10", true},
		{"0300.0.2.10", "192.0.2.10", true},
		{"192.0.2.010", "192.0.2.10", false},
		{"192.0.2.010", "192.0.2.8", true},
		{"192.0.522", "192.0.2.10", true},
		{"3221225994", "192.0.2.10", true},
		{"10.1.2.3", "10.0.0.0/255.0.0.0", true},
		{"10.1.2.3", "10.1", false},
		{"10.0.0.1", "10.1", true},
		{"2001:db8:aaaa::5%eth0", "2001:db8:aaaa::/48", true},
		{"fe80::1", "fe80::1%eth0", true},
		{"10.1.2.3, 192.0.2.10", "10.0.0.0/8", false},
		{"garbage", "garbage", false},
	}
	for _, c := range cases {
		if got := matchIPPattern(c.client, c.entry); got != c.want {
			t.Errorf("matchIPPattern(%q, %q) = %v, want %v", c.client, c.entry, got, c.want)
		}
	}
}
