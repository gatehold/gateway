package middleware

import "regexp"

// queryInText is a query string inside an error text: from a "?" to the next space or quote.
var queryInText = regexp.MustCompile(`\?[^\s"'<>]+`)

// logErr is the text of err for a log line on a request path. An upstream or URL error can
// carry the URL it was building or calling, and its query can carry access_token, key, extKey
// or token: every query string in the text is replaced by "?…".
func logErr(err error) string {
	if err == nil {
		return ""
	}
	return queryInText.ReplaceAllString(err.Error(), "?…")
}
