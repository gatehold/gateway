//go:build conformance

package middleware

// The conformance build lets endpoints reach the mock services on 127.0.0.1
// (test/conformance/run.sh). A normal build never sets it.
func init() { allowLoopbackEndpoints = true }
