package middleware

import (
	"net/netip"
	"strings"
)

// throttleClientKey is the client part (l2) of a throttling key, as soajs.controller
// mw/traffic/key.js. An IPv6 client is counted by its /64, written in the canonical form of
// RFC 5952 with the prefix length (2a02:1:2:3:4:5:6:7 -> 2a02:1:2:3::/64), so the addresses of
// one network share a counter. An IPv4-mapped IPv6 address (::ffff:a.b.c.d) is counted as its
// IPv4 address. An IPv4 address, and a value that is not an IP address, is the key as it is. Both
// gateways write the same keys, so they share the counters in mongo.
func throttleClientKey(ip string) string {
	if !strings.Contains(ip, ":") {
		return ip
	}
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return ip
	}
	addr = addr.WithZone("").Unmap()
	if addr.Is4() {
		return addr.String()
	}
	prefix, err := addr.Prefix(64)
	if err != nil {
		return ip
	}
	return prefix.String()
}
