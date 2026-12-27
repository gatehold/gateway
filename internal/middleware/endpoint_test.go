package middleware

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"strings"
	"testing"

	"github.com/gatehold/gateway/pkg/types"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

// loopbackEndpoints lets the endpoints of a test reach its server on 127.0.0.1, as the conformance
// build does.
func loopbackEndpoints(t *testing.T) {
	t.Helper()
	was := allowLoopbackEndpoints
	allowLoopbackEndpoints = true
	t.Cleanup(func() { allowLoopbackEndpoints = was })
}

// endpointEnv is newProxyEnv with an endpoint item "ext" whose URL is the test server.
func endpointEnv(t *testing.T) (*proxyEnv, string) {
	t.Helper()
	e := newProxyEnv(t, nil)
	base := "http://127.0.0.1:" + strconv.Itoa(e.port)
	e.reg.data.Services["ext"] = &types.ServiceConfig{
		Port: 9999, RequestTimeout: 30, Type: "endpoint", Version: "2",
		Versions: map[string]*types.VersionInfo{"1": {}, "2": {}},
		Endpoint: &types.Endpoint{
			URL:            base + "/base",
			URLs:           map[string]string{"1": base + "/v1base"},
			Secret:         &types.SecretHeader{Name: "X-Api-Key", Value: "item secret"},
			VersionSecrets: map[string]*types.SecretHeader{"1": {Name: "X-Api-Key", Value: "v1 secret"}},
		},
	}
	return e, base
}

// serveKey is serve with the request's key, as the key middleware sets it.
func (e *proxyEnv) serveKey(req *http.Request, key *types.Key) *httptest.ResponseRecorder {
	log := e.log
	if log == nil {
		log = zap.NewNop()
	}
	setKey := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			GetSOAJSContext(r.Context()).Key = key
			next.ServeHTTP(w, r)
		})
	}
	handler := Context(log, "test")(setKey(URL(nil)(GotoService(e.reg, e.aw, e.monitor(), &mockProvision{}, GatewayService{Name: "controller", Version: "1"})(InjectObj(e.reg, e.aw)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := GetSOAJSContext(r.Context())
		if ctx.Controller.Gotoservice == nil {
			w.WriteHeader(299)
			return
		}
		ctx.Controller.Gotoservice(w, r)
	}))))))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestEndpoint_ForwardsToTheItemURL(t *testing.T) {
	loopbackEndpoints(t)
	e, base := endpointEnv(t)

	// no version: the item's latest (2), src.url, the item's secret, the upstream's own Host
	req := httptest.NewRequest("POST", "/ext/a%2Fb/c?x=1", strings.NewReader("payload"))
	req.Host = "gateway.example"
	req.Header.Set("X-Api-Key", "forged by the caller")
	req.Header.Set("X-Custom", "v")
	rec := e.serve(req)
	if rec.Code != http.StatusTeapot || rec.Body.String() != "from the service" {
		t.Fatalf("%d %q", rec.Code, rec.Body.String())
	}
	got := e.got()
	if got.RequestURI != "/base/a%2Fb/c?x=1" || e.body.Load() != "payload" {
		t.Errorf("path %q body %v", got.RequestURI, e.body.Load())
	}
	if got.Header.Get("X-Api-Key") != "item secret" || got.Header.Get("X-Custom") != "v" {
		t.Errorf("headers %v", got.Header)
	}
	if want := strings.TrimPrefix(base, "http://"); got.Host != want {
		t.Errorf("Host %q, want the upstream's %q", got.Host, want)
	}

	// the environment's endpoints.deployed decides the version: 1, its URL and its secret
	e.reg.data.EndpointsDeployed = map[string][]string{"ext": {"1"}}
	e.serve(httptest.NewRequest("GET", "/ext/x", nil))
	if got := e.got(); got.RequestURI != "/v1base/x" || got.Header.Get("X-Api-Key") != "v1 secret" {
		t.Errorf("deployed version: %q %v", got.RequestURI, got.Header)
	}
	// the latest of endpoints.deployed
	e.reg.data.EndpointsDeployed = map[string][]string{"ext": {"1", "2"}}
	e.serve(httptest.NewRequest("GET", "/ext/x", nil))
	if got := e.got(); got.RequestURI != "/base/x" {
		t.Errorf("latest deployed: %q", got.RequestURI)
	}
	// a requested version
	e.serve(httptest.NewRequest("GET", "/ext/v1/x", nil))
	if got := e.got(); got.RequestURI != "/v1base/x" {
		t.Errorf("requested version: %q", got.RequestURI)
	}
}

func TestEndpoint_KeyURLGetsNoSecret(t *testing.T) {
	loopbackEndpoints(t)
	e, base := endpointEnv(t)
	key := &types.Key{Config: map[string]interface{}{"ext": map[string]interface{}{"url": base + "/keyed"}}}
	e.serveKey(httptest.NewRequest("GET", "/ext/x", nil), key)
	got := e.got()
	if got.RequestURI != "/keyed/x" {
		t.Errorf("key url: %q", got.RequestURI)
	}
	if got.Header.Get("X-Api-Key") != "" {
		t.Error("the item's secret header was sent to the URL the key's config gives")
	}
	// the key's urls entry of the version wins over its url
	key.Config["ext"].(map[string]interface{})["urls"] = []interface{}{map[string]interface{}{"version": "1", "url": base + "/keyedv1"}}
	e.serveKey(httptest.NewRequest("GET", "/ext/v1/x", nil), key)
	if got := e.got(); got.RequestURI != "/keyedv1/x" || got.Header.Get("X-Api-Key") != "" {
		t.Errorf("key urls: %q %v", got.RequestURI, got.Header)
	}
}

func TestEndpoint_NoRoute(t *testing.T) {
	loopbackEndpoints(t)
	e, _ := endpointEnv(t)
	// no port: no route, as Node.js (extractBuildParameters.js:45)
	e.reg.data.Services["ext"].Port = 0
	if rec := e.serve(httptest.NewRequest("GET", "/ext/x", nil)); !strings.Contains(rec.Body.String(), `"code":130`) {
		t.Errorf("no port: %d %s", rec.Code, rec.Body.String())
	}
	// no version anywhere
	e.reg.data.Services["ext"].Port, e.reg.data.Services["ext"].Version = 9999, ""
	if rec := e.serve(httptest.NewRequest("GET", "/ext/x", nil)); !strings.Contains(rec.Body.String(), `"code":130`) {
		t.Errorf("no version: %d %s", rec.Code, rec.Body.String())
	}
	// not an apibuilder item: a service, which needs hosts
	e.reg.data.Services["ext"].Version, e.reg.data.Services["ext"].Type = "2", ""
	if rec := e.serve(httptest.NewRequest("GET", "/ext/x", nil)); !strings.Contains(rec.Body.String(), `"code":130`) {
		t.Errorf("not apibuilder: %d %s", rec.Code, rec.Body.String())
	}
}

func TestEndpoint_RefusedAddressAnswers133AndLogs(t *testing.T) {
	e, _ := endpointEnv(t) // loopback refused, as in a normal build
	core, logs := observer.New(zap.ErrorLevel)
	e.log = zap.New(core)
	rec := e.serve(httptest.NewRequest("GET", "/ext/x?token=s3cr3t", nil))
	if !strings.Contains(rec.Body.String(), `"code":133`) {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	if e.got() != nil {
		t.Fatal("the call reached the server")
	}
	entries := logs.All()
	if len(entries) != 1 || !strings.Contains(entries[0].Message, "Endpoint [ext@2] refused") || !strings.Contains(entries[0].Message, "127.0.0.1") {
		t.Fatalf("log: %+v", entries)
	}
	for _, en := range entries {
		if strings.Contains(en.Message, "s3cr3t") || strings.Contains(en.Message, "item secret") {
			t.Errorf("the log has the query or the secret: %s", en.Message)
		}
	}
	// a URL that is not http or https
	e.reg.data.Services["ext"].Endpoint.URL = "ftp://example.com/x"
	if rec := e.serve(httptest.NewRequest("GET", "/ext/x", nil)); !strings.Contains(rec.Body.String(), `"code":133`) {
		t.Errorf("ftp: %d %s", rec.Code, rec.Body.String())
	}
}

func TestEndpointAddressAllowed(t *testing.T) {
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
		if got := endpointAddressAllowed(netip.MustParseAddr(c.addr)); got != c.ok {
			t.Errorf("%s: %v, want %v", c.addr, got, c.ok)
		}
	}
	loopbackEndpoints(t)
	if !endpointAddressAllowed(netip.MustParseAddr("127.0.0.1")) || endpointAddressAllowed(netip.MustParseAddr("169.254.169.254")) {
		t.Error("the conformance switch allows loopback only")
	}
}

func TestEndpointGuard_NameResolvingToARefusedAddress(t *testing.T) {
	// "localhost" resolves to loopback: refused at connect time, after DNS
	out, _ := http.NewRequest("GET", "http://localhost:1/x", nil)
	_, err := endpointTransport.RoundTrip(out)
	if _, refused := refusedAddress(err); !refused {
		t.Fatalf("localhost: %v", err)
	}
}
