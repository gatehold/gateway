package middleware

import (
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"syscall"
	"time"

	"github.com/gatehold/gateway/pkg/lib"
	"github.com/gatehold/gateway/pkg/types"
)

// An endpoint item (docs/data-schema/marketplace.md) is an API outside the cluster: its calls go
// to the item's URL rather than to a host awareness knows, as the Node.js gateway forwards them
// (mw/gotoService/lib/extractBuildParameters.js:46, 73-89; lib/preRedirect.js:129-150).

// isEndpoint reports whether the service entry is an endpoint item the gateway forwards to its URL:
// type "endpoint" from an apibuilder item (pkg/registry addService).
func isEndpoint(svc *types.ServiceConfig) bool {
	return svc != nil && svc.Type == "endpoint" && svc.Endpoint != nil
}

// endpointVersion is the version an endpoint call without one goes to: the latest of the
// environment's endpoints.deployed for the item, else the item's latest version, else none
// (extractBuildParameters.js:74-89).
func endpointVersion(reg *types.RegistryData, name string, svc *types.ServiceConfig) string {
	if deployed := reg.EndpointsDeployed[name]; len(deployed) > 0 {
		latest := deployed[0]
		for _, v := range deployed[1:] {
			if lib.IsLatest(v, latest) {
				latest = v
			}
		}
		return latest
	}
	return svc.Version
}

// endpointUpstream is where an endpoint call goes, as preRedirect.js:129-149 chooses it: src.url,
// or the src.urls entry of the version; the key's config.<name>.url, or its urls entry of the
// version, take their place. The item's secret header (the version's, else the item's) is sent
// only to the item's own URL: a URL the key's config gives gets none, so whoever can write a
// key's config cannot have the secret sent to a host of their choosing.
func endpointUpstream(svc *types.ServiceConfig, name, version string, key *types.Key) (base string, secret *types.SecretHeader) {
	ep := svc.Endpoint
	base = ep.URL
	if u, ok := ep.URLs[version]; ok && version != "" {
		base = u
	}
	secret = ep.Secret
	if h, ok := ep.VersionSecrets[version]; ok && version != "" {
		secret = h
	}
	if key == nil {
		return base, secret
	}
	conf, _ := key.Config[name].(map[string]interface{})
	if u, _ := conf["url"].(string); u != "" {
		base, secret = u, nil
	}
	if urls, _ := conf["urls"].([]interface{}); version != "" {
		for _, entry := range urls {
			m, _ := entry.(map[string]interface{})
			if v, _ := m["version"].(string); v == version {
				if u, _ := m["url"].(string); u != "" {
					base, secret = u, nil
				}
			}
		}
	}
	return base, secret
}

// endpointTarget is the URL of the call: the upstream followed by the request's path and query
// after the service name (uri = host + url, preRedirect.js:125), over http or https only.
func endpointTarget(base, rest string) (*url.URL, error) {
	u, err := url.Parse(base + rest)
	if err != nil {
		return nil, err
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errEndpointURL
	}
	return u, nil
}

var errEndpointURL = errors.New("endpoint URL is not an http or https URL")

// refusedAddressError is a connection the guard refused: the endpoint's host is, or resolves to,
// an address of the gateway's own machine or of the cloud metadata service.
type refusedAddressError struct{ addr netip.Addr }

func (e *refusedAddressError) Error() string { return "endpoint address refused: " + e.addr.String() }

// allowLoopbackEndpoints lets an endpoint reach a loopback address. Only the conformance build
// (-tags conformance) sets it, for its mock services on 127.0.0.1; no setting changes it.
var allowLoopbackEndpoints = false

var (
	metadataV6 = netip.MustParseAddr("fd00:ec2::254")
	thisHostV4 = netip.MustParsePrefix("0.0.0.0/8")
	nat64      = netip.MustParsePrefix("64:ff9b::/96")
)

// endpointAddressAllowed reports whether an endpoint may connect to the address: not loopback,
// unspecified (0.0.0.0/8, ::), link-local (169.254.0.0/16, fe80::/10, the cloud metadata service
// among them) or fd00:ec2::254, also as an IPv4-mapped or NAT64 address. Private ranges are
// allowed: an endpoint may be an API on the operator's network.
func endpointAddressAllowed(a netip.Addr) bool {
	a = a.Unmap()
	if a.Is6() && nat64.Contains(a) {
		b := a.As16()
		a = netip.AddrFrom4([4]byte{b[12], b[13], b[14], b[15]})
	}
	switch {
	case a.IsLoopback():
		return allowLoopbackEndpoints
	case a.IsUnspecified(), a.IsLinkLocalUnicast(), a.IsLinkLocalMulticast(), a == metadataV6:
		return false
	case a.Is4() && thisHostV4.Contains(a):
		return false
	}
	return true
}

// guardEndpointDial refuses, at connect time and so after DNS, an address the endpoint may not
// reach: a name that resolves to one is refused as the address itself is.
func guardEndpointDial(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	a, err := netip.ParseAddr(host)
	if err != nil {
		return err
	}
	if !endpointAddressAllowed(a) {
		return &refusedAddressError{addr: a.Unmap()}
	}
	return nil
}

// endpointTransport sends the calls to endpoints: like proxyTransport, with the address guard and
// no proxy from the environment (the guard checks the address the call connects to).
var endpointTransport http.RoundTripper = &http.Transport{
	DialContext: (&net.Dialer{
		Timeout: 30 * time.Second, KeepAlive: 30 * time.Second, Control: guardEndpointDial,
	}).DialContext,
	ForceAttemptHTTP2:   true,
	TLSHandshakeTimeout: 10 * time.Second,
	MaxIdleConns:        100,
	MaxIdleConnsPerHost: 10,
	IdleConnTimeout:     90 * time.Second,
}

// refusedAddress is the address the guard refused in a call's error, if it did.
func refusedAddress(err error) (netip.Addr, bool) {
	var re *refusedAddressError
	if errors.As(err, &re) {
		return re.addr, true
	}
	return netip.Addr{}, false
}

// alwaysHealthy is the renewal check of an endpoint call: the gateway does not call an external
// API's health path, so a slow call is renewed up to requestTimeoutRenewal times, then answers
// 134 (docs/differences.md).
func alwaysHealthy() bool { return true }
