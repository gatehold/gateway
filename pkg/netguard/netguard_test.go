package netguard

import (
	"net/netip"
	"testing"
)

func TestAddressAllowed(t *testing.T) {
	for _, c := range []struct {
		addr string
		ok   bool
	}{
		{"169.254.169.254", false}, {"169.254.0.1", false}, {"fe80::1", false}, {"fd00:ec2::254", false},
		{"127.0.0.1", false}, {"127.8.9.10", false}, {"::1", false}, {"0.0.0.0", false}, {"0.1.2.3", false}, {"::", false},
		{"::ffff:169.254.169.254", false}, {"::ffff:127.0.0.1", false}, {"64:ff9b::a9fe:a9fe", false},
		{"10.0.0.5", true}, {"172.16.3.4", true}, {"192.168.1.1", true}, {"fd00::1", true}, {"fd00:ec2::253", true},
		{"93.184.216.34", true}, {"2606:4700::1111", true},
	} {
		if got := AddressAllowed(netip.MustParseAddr(c.addr)); got != c.ok {
			t.Errorf("%s: %v, want %v", c.addr, got, c.ok)
		}
	}
}

func TestIsLoopback(t *testing.T) {
	for _, c := range []struct {
		addr string
		ok   bool
	}{
		{"127.0.0.1", true}, {"::1", true}, {"::ffff:127.0.0.1", true}, {"64:ff9b::7f00:1", true},
		{"169.254.169.254", false}, {"10.0.0.5", false},
	} {
		if got := IsLoopback(netip.MustParseAddr(c.addr)); got != c.ok {
			t.Errorf("%s: %v, want %v", c.addr, got, c.ok)
		}
	}
}

func TestNameRefused(t *testing.T) {
	for _, c := range []struct {
		host string
		ok   bool
	}{
		{"metadata.google.internal", true}, {"METADATA.google.internal.", true},
		{"metadata.google.internal.example.com", false}, {"api.example.com", false}, {"", false},
	} {
		if got := NameRefused(c.host); got != c.ok {
			t.Errorf("%q: %v, want %v", c.host, got, c.ok)
		}
	}
}
