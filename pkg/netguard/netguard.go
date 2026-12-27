// Package netguard holds the addresses and names an endpoint item may not point at: the gateway
// refuses them when it connects to an endpoint, after DNS (internal/middleware/endpoint.go), and
// the services that write endpoint items refuse them when they save one. One table for both.
package netguard

import (
	"net/netip"
	"strings"
)

var (
	metadataV6 = netip.MustParseAddr("fd00:ec2::254")
	thisHostV4 = netip.MustParsePrefix("0.0.0.0/8")
	nat64      = netip.MustParsePrefix("64:ff9b::/96")
)

// Normalize is the address as the rules read it: an IPv4-mapped address as IPv4, and a NAT64
// address (64:ff9b::/96) as the IPv4 address it embeds.
func Normalize(a netip.Addr) netip.Addr {
	a = a.Unmap()
	if a.Is6() && nat64.Contains(a) {
		b := a.As16()
		a = netip.AddrFrom4([4]byte{b[12], b[13], b[14], b[15]})
	}
	return a
}

// IsLoopback reports whether the address, normalized, is a loopback address.
func IsLoopback(a netip.Addr) bool {
	return Normalize(a).IsLoopback()
}

// AddressAllowed reports whether an endpoint may point at the address: not loopback, unspecified
// (0.0.0.0/8, ::), link-local (169.254.0.0/16, fe80::/10, the cloud metadata service among them)
// or fd00:ec2::254, also as an IPv4-mapped or NAT64 address. Private ranges are allowed: an
// endpoint may be an API on the operator's network.
func AddressAllowed(a netip.Addr) bool {
	a = Normalize(a)
	switch {
	case a.IsLoopback(), a.IsUnspecified(), a.IsLinkLocalUnicast(), a.IsLinkLocalMulticast(), a == metadataV6:
		return false
	case a.Is4() && thisHostV4.Contains(a):
		return false
	}
	return true
}

// refusedNames are host names refused before any DNS: the cloud metadata service's name, which
// resolves to a link-local address only from inside the cloud.
var refusedNames = []string{"metadata.google.internal"}

// NameRefused reports whether an endpoint may not point at the host name, compared without case
// and without a trailing dot. An address is checked with AddressAllowed, by the caller, after DNS.
func NameRefused(host string) bool {
	h := strings.TrimSuffix(strings.ToLower(host), ".")
	for _, n := range refusedNames {
		if h == n {
			return true
		}
	}
	return false
}
