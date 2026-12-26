package lib

import (
	"math"
	"regexp"
	"unicode/utf16"
	"unicode/utf8"
)

// The client address is matched against the extKey geo lists and mt.whitelist as the Node.js
// gateway matches it: soajs.controller 4.3.42 mw/mt/utils.js blockContains over netmask 2.1.1.
//
//   - An entry is an IPv6 block when the part before its first "/" has a ":", an IPv4 block
//     otherwise. An entry that netmask does not parse matches nothing.
//   - When the client address is an IPv4 or IPv6 address as Node.js net.isIP reads it, an entry
//     of the other family never matches.
//   - Otherwise the address is read as netmask reads it: IPv4 parts in decimal, octal ("010") or
//     hexadecimal ("0x0a"), one to four parts ("10.1" is 10.0.0.1), and IPv6 with a zone and an
//     IPv4 tail; an address with a "/" is a block that must lie inside the entry.
//
// Strings are read as JavaScript reads them, in UTF-16 code units: a header value byte by byte
// (Node.js reads header values as latin1), an entry from its UTF-8.

// nodeIPv4 and nodeIPv6 are Node.js net.isIPv4 and net.isIPv6 (lib/internal/net.js).
var (
	nodeIPv4Seg = `(?:25[0-5]|2[0-4][0-9]|1[0-9][0-9]|[1-9][0-9]|[0-9])`
	nodeIPv4Str = `(?:` + nodeIPv4Seg + `\.){3}` + nodeIPv4Seg
	nodeIPv6Seg = `(?:[0-9a-fA-F]{1,4})`
	nodeIPv4    = regexp.MustCompile(`^` + nodeIPv4Str + `$`)
	nodeIPv6    = regexp.MustCompile(`^(?:` +
		`(?:` + nodeIPv6Seg + `:){7}(?:` + nodeIPv6Seg + `|:)|` +
		`(?:` + nodeIPv6Seg + `:){6}(?:` + nodeIPv4Str + `|:` + nodeIPv6Seg + `|:)|` +
		`(?:` + nodeIPv6Seg + `:){5}(?::` + nodeIPv4Str + `|(?::` + nodeIPv6Seg + `){1,2}|:)|` +
		`(?:` + nodeIPv6Seg + `:){4}(?:(?::` + nodeIPv6Seg + `){0,1}:` + nodeIPv4Str + `|(?::` + nodeIPv6Seg + `){1,3}|:)|` +
		`(?:` + nodeIPv6Seg + `:){3}(?:(?::` + nodeIPv6Seg + `){0,2}:` + nodeIPv4Str + `|(?::` + nodeIPv6Seg + `){1,4}|:)|` +
		`(?:` + nodeIPv6Seg + `:){2}(?:(?::` + nodeIPv6Seg + `){0,3}:` + nodeIPv4Str + `|(?::` + nodeIPv6Seg + `){1,5}|:)|` +
		`(?:` + nodeIPv6Seg + `:){1}(?:(?::` + nodeIPv6Seg + `){0,4}:` + nodeIPv4Str + `|(?::` + nodeIPv6Seg + `){1,6}|:)|` +
		`(?::(?:(?::` + nodeIPv6Seg + `){0,5}:` + nodeIPv4Str + `|(?::` + nodeIPv6Seg + `){1,7}|:))` +
		`)(?:%[0-9a-zA-Z-.:]{1,})?$`)
)

// IPEntryReadable reports whether the Node.js matcher reads an IP list entry: an entry it does not
// read matches no address.
func IPEntryReadable(entry string) bool {
	_, ok := parseNetmask(fromUTF8(entry))
	return ok
}

// MatchIP reports whether a client address matches an IP list entry, as Node.js decides.
func MatchIP(clientIP, pattern string) bool {
	block, ok := parseNetmask(fromUTF8(pattern))
	if !ok {
		return false
	}
	client := fromLatin1(clientIP)
	if family := nodeIPFamily(client); family != 0 && (family == 6) != block.v6 {
		return false
	}
	return block.containsClient(client)
}

// jsString is a JavaScript string: UTF-16 code units.
type jsString []uint16

func fromUTF8(s string) jsString {
	if !utf8.ValidString(s) {
		return fromLatin1(s)
	}
	return jsString(utf16.Encode([]rune(s)))
}

func fromLatin1(s string) jsString {
	out := make(jsString, len(s))
	for i := 0; i < len(s); i++ {
		out[i] = uint16(s[i])
	}
	return out
}

func (s jsString) indexOf(c uint16) int {
	for i, u := range s {
		if u == c {
			return i
		}
	}
	return -1
}

func (s jsString) lastIndexOf(c uint16) int {
	for i := len(s) - 1; i >= 0; i-- {
		if s[i] == c {
			return i
		}
	}
	return -1
}

func (s jsString) indexOfPair(a, b uint16) int {
	for i := 0; i+1 < len(s); i++ {
		if s[i] == a && s[i+1] == b {
			return i
		}
	}
	return -1
}

func (s jsString) split(c uint16) []jsString {
	var parts []jsString
	start := 0
	for i, u := range s {
		if u == c {
			parts = append(parts, s[start:i])
			start = i + 1
		}
	}
	return append(parts, s[start:])
}

// ascii is the string when it is ASCII only.
func (s jsString) ascii() (string, bool) {
	b := make([]byte, len(s))
	for i, u := range s {
		if u >= 0x80 {
			return "", false
		}
		b[i] = byte(u)
	}
	return string(b), true
}

func nodeIPFamily(s jsString) int {
	a, ok := s.ascii()
	if !ok {
		return 0
	}
	if nodeIPv4.MatchString(a) {
		return 4
	}
	if nodeIPv6.MatchString(a) {
		return 6
	}
	return 0
}

// u128 is an IPv6 address or mask.
type u128 struct{ hi, lo uint64 }

func (a u128) and(b u128) u128 { return u128{a.hi & b.hi, a.lo & b.lo} }
func (a u128) or(b u128) u128  { return u128{a.hi | b.hi, a.lo | b.lo} }
func (a u128) not() u128       { return u128{^a.hi, ^a.lo} }

func prefixMask(bits int) u128 {
	switch {
	case bits <= 0:
		return u128{}
	case bits >= 128:
		return u128{^uint64(0), ^uint64(0)}
	case bits <= 64:
		return u128{^uint64(0) << (64 - bits), 0}
	default:
		return u128{^uint64(0), ^uint64(0) << (128 - bits)}
	}
}

// netmaskBlock is a parsed netmask entry: the network, its mask and its last address.
type netmaskBlock struct {
	v6                 bool
	net4, mask4, last4 uint32
	net6, mask6, last6 u128
}

// parseNetmask is new Netmask(entry) (dist/netmask.js), false where it throws.
func parseNetmask(s jsString) (netmaskBlock, bool) {
	addr := s
	if i := s.indexOf('/'); i != -1 {
		addr = s[:i]
	}
	if addr.indexOf(':') != -1 {
		return parseNetmask6(s)
	}
	return parseNetmask4(s)
}

// parseNetmask4 is Netmask4Impl's constructor (dist/netmask4.js).
func parseNetmask4(s jsString) (netmaskBlock, bool) {
	// net.split('/', 2)
	parts := s.split('/')
	netPart := parts[0]
	var maskStr jsString
	if len(parts) > 1 {
		maskStr = parts[1]
	}
	var bitmask float64
	var maskLong uint32
	switch {
	case len(maskStr) == 0:
		bitmask, maskLong = 32, 0xffffffff
	case maskStr.indexOf('.') != -1:
		m, ok := ip2long(maskStr)
		if !ok {
			return netmaskBlock{}, false
		}
		maskLong = m
		bitmask = math.NaN()
		for i := 32; i >= 0; i-- {
			if m == uint32(0xffffffff)<<uint((32-i)&31) {
				bitmask = float64(i)
				break
			}
		}
	default:
		bitmask = jsParseInt(maskStr, 10)
		if bitmask > 0 && bitmask <= 32 {
			maskLong = uint32(0xffffffff) << uint(32-int(bitmask))
		}
	}
	n, ok := ip2long(netPart)
	if !ok || !(bitmask <= 32) {
		return netmaskBlock{}, false
	}
	netLong := n & maskLong
	// broadcast or last: long2ip(netLong + size - 1), size = 2^(32 - bitmask), in doubles
	last := jsToUint32(float64(netLong) + math.Pow(2, 32-bitmask) - 1)
	return netmaskBlock{net4: netLong, mask4: maskLong, last4: last}, true
}

// parseNetmask6 is Netmask6Impl's constructor (dist/netmask6.js).
func parseNetmask6(s jsString) (netmaskBlock, bool) {
	prefix := 128.0
	netPart := s
	if i := s.indexOf('/'); i != -1 {
		prefix = jsParseInt(s[i+1:], 10)
		netPart = s[:i]
	}
	if math.IsNaN(prefix) || prefix < 0 || prefix > 128 {
		return netmaskBlock{}, false
	}
	mask := prefixMask(int(prefix))
	addr, ok := ip6bigint(netPart)
	if !ok {
		return netmaskBlock{}, false
	}
	net := addr.and(mask)
	return netmaskBlock{v6: true, net6: net, mask6: mask, last6: net.or(mask.not())}, true
}

// containsClient is Netmask.contains(client) for a client address string.
func (b netmaskBlock) containsClient(c jsString) bool {
	if c.indexOf('/') > 0 {
		w, ok := parseNetmask(c)
		if !ok || w.v6 != b.v6 {
			return false
		}
		if b.v6 {
			return w.net6.and(b.mask6) == b.net6 && w.last6.and(b.mask6) == b.net6
		}
		return w.net4&b.mask4 == b.net4&b.mask4 && w.last4&b.mask4 == b.net4&b.mask4
	}
	if b.v6 {
		a, ok := ip6bigint(c)
		return ok && a.and(b.mask6) == b.net6
	}
	n, ok := ip2long(c)
	return ok && n&b.mask4 == b.net4&b.mask4
}

// parseNum is netmask4's parseNum: one IPv4 part in decimal, octal or hexadecimal, wrapping at
// 2^32 as ">>> 0" does. It returns the value and the code units read.
func parseNum(s jsString) (uint32, int, bool) {
	var n uint32
	base, dmax := uint32(10), uint16('9')
	i := 0
	if len(s) > 1 && s[0] == '0' {
		if s[1] == 'x' || s[1] == 'X' {
			i, base = 2, 16
		} else if s[1] >= '0' && s[1] <= '9' {
			i, base, dmax = 1, 8, '7'
		}
	}
	start := i
	for ; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= '0' && c <= dmax:
			n = n*base + uint32(c-'0')
		case base == 16 && c >= 'a' && c <= 'f':
			n = n*base + uint32(10+c-'a')
		case base == 16 && c >= 'A' && c <= 'F':
			n = n*base + uint32(10+c-'A')
		default:
			goto done
		}
	}
done:
	if i == start {
		return 0, 0, false
	}
	return n, i, true
}

// ip2long is netmask4's ip2long.
func ip2long(ip jsString) (uint32, bool) {
	var b []uint32
	for i := 0; i <= 3; i++ {
		if len(ip) == 0 {
			break
		}
		if i > 0 {
			if ip[0] != '.' {
				return 0, false
			}
			ip = ip[1:]
		}
		n, c, ok := parseNum(ip)
		if !ok {
			return 0, false
		}
		ip = ip[c:]
		b = append(b, n)
	}
	if len(ip) != 0 {
		return 0, false
	}
	switch len(b) {
	case 1:
		return b[0], true
	case 2:
		if b[0] > 0xff || b[1] > 0xffffff {
			return 0, false
		}
		return b[0]<<24 | b[1], true
	case 3:
		if b[0] > 0xff || b[1] > 0xff || b[2] > 0xffff {
			return 0, false
		}
		return b[0]<<24 | b[1]<<16 | b[2], true
	case 4:
		if b[0] > 0xff || b[1] > 0xff || b[2] > 0xff || b[3] > 0xff {
			return 0, false
		}
		return b[0]<<24 | b[1]<<16 | b[2]<<8 | b[3], true
	}
	return 0, false
}

// ip6bigint is netmask6's ip6bigint: a zone is dropped, an IPv4 tail replaces the last 32 bits.
func ip6bigint(ip jsString) (u128, bool) {
	if z := ip.indexOf('%'); z != -1 {
		ip = ip[:z]
	}
	if lc := ip.lastIndexOf(':'); lc != -1 && ip[lc:].indexOf('.') != -1 {
		v4, ok := ip2long(ip[lc+1:])
		if !ok {
			return u128{}, false
		}
		prefix := append(append(jsString{}, ip[:lc+1]...), '0', ':', '0')
		p, ok := parseIPv6Pure(prefix)
		if !ok {
			return u128{}, false
		}
		return u128{p.hi, p.lo&^0xffffffff | uint64(v4)}, true
	}
	return parseIPv6Pure(ip)
}

// parseIPv6Pure is netmask6's parseIPv6Pure: each group read with parseInt(group, 16).
func parseIPv6Pure(ip jsString) (u128, bool) {
	var groups []jsString
	if dc := ip.indexOfPair(':', ':'); dc != -1 {
		left, right := ip[:dc], ip[dc+2:]
		var lg, rg []jsString
		if len(left) > 0 {
			lg = left.split(':')
		}
		if len(right) > 0 {
			rg = right.split(':')
		}
		missing := 8 - len(lg) - len(rg)
		if missing < 0 {
			return u128{}, false
		}
		groups = append(groups, lg...)
		for i := 0; i < missing; i++ {
			groups = append(groups, jsString{'0'})
		}
		groups = append(groups, rg...)
	} else {
		groups = ip.split(':')
	}
	if len(groups) != 8 {
		return u128{}, false
	}
	var r u128
	for _, g := range groups {
		if len(g) == 0 || len(g) > 4 {
			return u128{}, false
		}
		v := jsParseInt(g, 16)
		if math.IsNaN(v) || v < 0 || v > 0xffff {
			return u128{}, false
		}
		r = u128{r.hi<<16 | r.lo>>48, r.lo<<16 | uint64(v)}
	}
	return r, true
}

// jsParseInt is JavaScript parseInt(s, radix) for radix 10 or 16: leading white space, a sign,
// "0x" for radix 16, then the longest run of digits; NaN when there is none.
func jsParseInt(s jsString, radix int) float64 {
	i := 0
	for i < len(s) && jsSpace(s[i]) {
		i++
	}
	sign := 1.0
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		if s[i] == '-' {
			sign = -1
		}
		i++
	}
	if radix == 16 && i+1 < len(s) && s[i] == '0' && (s[i+1] == 'x' || s[i+1] == 'X') {
		i += 2
	}
	start := i
	v := 0.0
	for ; i < len(s); i++ {
		d := digitValue(s[i])
		if d < 0 || d >= radix {
			break
		}
		v = v*float64(radix) + float64(d)
	}
	if i == start {
		return math.NaN()
	}
	return sign * v
}

func digitValue(c uint16) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'z':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'Z':
		return int(c-'A') + 10
	}
	return -1
}

// jsSpace is a JavaScript StrWhiteSpaceChar: white space and line terminators.
func jsSpace(c uint16) bool {
	switch c {
	case 0x09, 0x0a, 0x0b, 0x0c, 0x0d, 0x20, 0xa0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000, 0xfeff:
		return true
	}
	return c >= 0x2000 && c <= 0x200a
}

// jsToUint32 is ECMAScript ToUint32.
func jsToUint32(f float64) uint32 {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0
	}
	m := math.Mod(math.Trunc(f), 4294967296)
	if m < 0 {
		m += 4294967296
	}
	return uint32(m)
}
