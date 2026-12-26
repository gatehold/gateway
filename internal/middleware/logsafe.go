package middleware

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
)

// logErr is the text of err for a log line on a request path. An upstream or URL error can
// carry the URL it was building or calling, whose query, fragment or userinfo can hold
// access_token, key, extKey, token or a password:
//   - a *url.Error (anywhere in the chain) is formatted from a copy of its URL with only scheme,
//     host and path, never from its own text;
//   - any other text has each query string replaced by "?…" and each userinfo dropped.
func logErr(err error) string {
	if err == nil {
		return ""
	}
	var ue *url.Error
	if !errors.As(err, &ue) {
		return stripText(err.Error())
	}
	inner := ""
	if ue.Err != nil {
		inner = stripText(ue.Err.Error())
	}
	safe := ue.Op + ` "` + safeURL(ue.URL) + `": ` + inner
	if _, direct := err.(*url.Error); direct {
		return safe
	}
	// a wrapped url.Error: its text inside the wrapping text is replaced by the safe one
	text, own := err.Error(), ue.Error()
	if i := strings.Index(text, own); i != -1 {
		return stripText(text[:i]) + safe + stripText(text[i+len(own):])
	}
	return stripText(text)
}

// safeURL is raw with scheme, host and path only: no userinfo, query or fragment. A URL that
// does not parse is cut at its first "?" or "#", and its userinfo dropped.
func safeURL(raw string) string {
	if u, err := url.Parse(raw); err == nil {
		c := *u
		c.User, c.RawQuery, c.ForceQuery, c.Fragment, c.RawFragment = nil, "", false, "", ""
		return c.String()
	}
	s := raw
	if i := strings.IndexAny(s, "?#"); i != -1 {
		s = s[:i]
	}
	return dropUserinfo(s)
}

// userinfoInText is the userinfo of a URL in a text: from "://" to the "@" before the host.
var userinfoInText = regexp.MustCompile(`://[^\s/\\"@]*@`)

func dropUserinfo(s string) string { return userinfoInText.ReplaceAllString(s, "://") }

// stripText replaces each query string in a text by "?…": inside a double-quoted part (Go's %q,
// escapes included) up to its closing quote, elsewhere up to the next space. Userinfo is dropped.
func stripText(s string) string {
	var b strings.Builder
	inQuote := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case inQuote && c == '\\' && i+1 < len(s):
			b.WriteByte(c)
			b.WriteByte(s[i+1])
			i++
		case c == '"':
			inQuote = !inQuote
			b.WriteByte(c)
		case c == '?' && i+1 < len(s) && !isSpaceByte(s[i+1]) && s[i+1] != '"':
			b.WriteString("?…")
			j := i + 1
			for j < len(s) {
				if inQuote {
					if s[j] == '\\' {
						j += 2
						continue
					}
					if s[j] == '"' {
						break
					}
				} else if isSpaceByte(s[j]) {
					break
				}
				j++
			}
			i = j - 1
		default:
			b.WriteByte(c)
		}
	}
	return dropUserinfo(b.String())
}

func isSpaceByte(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }
