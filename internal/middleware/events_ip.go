package middleware

import "net/netip"

// The ip of a call event, by the custom registry gateway events.ip, as soajs.controller
// mw/events/ip.js:
//   - "full" (the default, and for a value that is not known): the address as the gateway got it;
//   - "truncate": an IPv4 address keeps its first 24 bits (203.0.113.77 -> 203.0.113.0), an IPv6
//     address its first 48 bits, in the canonical compressed form of RFC 5952
//     (2001:db8:1:2::5 -> 2001:db8:1::); an IPv4-mapped IPv6 address (::ffff:a.b.c.d) is
//     truncated as IPv4 and written as IPv4. A value that is not an IP address is left out;
//   - "none": no ip.

const (
	eventsIPFull     = "full"
	eventsIPTruncate = "truncate"
	eventsIPNone     = "none"
)

// eventsIPMode is the mode of an events.ip value, and whether the value is known. A missing value
// is full.
func eventsIPMode(v interface{}, has bool) (string, bool) {
	if !has || v == nil {
		return eventsIPFull, true
	}
	switch s, _ := v.(string); s {
	case eventsIPFull, eventsIPTruncate, eventsIPNone:
		return s, true
	}
	return eventsIPFull, false
}

// truncateIP is the address truncated, "" when it is not an IP address.
func truncateIP(ip string) string {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return ""
	}
	addr = addr.WithZone("").Unmap()
	bits := 48
	if addr.Is4() {
		bits = 24
	}
	prefix, err := addr.Prefix(bits)
	if err != nil {
		return ""
	}
	return prefix.Addr().String()
}

// eventIP is the ip of the event in a mode, "" for none.
func eventIP(ip, mode string) string {
	switch mode {
	case eventsIPNone:
		return ""
	case eventsIPTruncate:
		return truncateIP(ip)
	}
	return ip
}
