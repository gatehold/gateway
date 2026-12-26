package middleware

import (
	"github.com/gatehold/gateway/pkg/registry"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gatehold/gateway/internal/config"
	"github.com/gatehold/gateway/pkg/types"
	"go.uber.org/zap"
)

// mockRegistryMT implements registry.Registry for MT tests
type mockRegistryMT struct {
	data *types.RegistryData
}

func (m *mockRegistryMT) Load(env string) error                    { return nil }
func (m *mockRegistryMT) Reload() error                            { return nil }
func (m *mockRegistryMT) Get() *types.RegistryData                 { return m.data }
func (m *mockRegistryMT) RegisterHost(info types.HostRecord) error { return nil }
func (m *mockRegistryMT) GetHost(serviceName, version string) (*types.HostInfo, error) {
	return nil, nil
}
func (m *mockRegistryMT) GetEnvironment() string { return "test" }

// =============================================================================
// MT Middleware Tests
// =============================================================================

func TestMT_SkipsWhenNoKey(t *testing.T) {
	logger, _ := zap.NewDevelopment()
	prov := &mockProvision{}
	reg := &mockRegistryMT{}

	contextMW := Context(logger, "test")
	mtMW := MT(prov, reg, "test")

	called := false
	handler := contextMW(mtMW(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	})))

	req := httptest.NewRequest("GET", "/test", nil)
	// No key header - should skip MT processing
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if !called {
		t.Error("Handler should be called when no key present")
	}
	if rec.Code != http.StatusOK {
		t.Errorf("Status = %d, want %d", rec.Code, http.StatusOK)
	}
}

func mtKey(extKey, pkg string) *types.Key {
	return &types.Key{
		InternalKey: "ikey",
		ExtKey:      extKey,
		Env:         "TEST",
		Tenant:      types.KeyTenant{ID: "tenant-123", Code: "MYTEN", Name: "My Tenant"},
		Application: types.KeyApplication{Product: "PROD", Package: pkg},
	}
}

func mtRegistry() *mockRegistryMT {
	return &mockRegistryMT{data: &types.RegistryData{
		ServiceConfig: &types.GlobalServiceConfig{},
		Services: map[string]*types.ServiceConfig{"svc": {Versions: map[string]*types.VersionInfo{
			"1": {ExtKeyRequired: true, OAuth: true},
		}}},
	}}
}

func runMT(t *testing.T, prov *mockProvision, extKey string) (*httptest.ResponseRecorder, *SOAJSContext) {
	t.Helper()
	reg := mtRegistry()
	var captured *SOAJSContext
	handler := Context(zap.NewNop(), "test")(URL(nil)(Key(prov, reg, "test")(KeyACL()(MT(prov, reg, "test")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured = GetSOAJSContext(r.Context())
		w.WriteHeader(http.StatusOK)
	}))))))
	req := httptest.NewRequest("GET", "/svc/v1/test", nil)
	req.Header.Set(config.HeaderSOAJSKey, extKey)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec, captured
}

// A package that does not load answers 152, as in Node.js.
func TestMT_RejectsKeyWithoutPackage(t *testing.T) {
	prov := &mockProvision{keys: map[string]*types.Key{"pkg-key": mtKey("pkg-key", "PROD_MISSING")}}
	rec, _ := runMT(t, prov, "pkg-key")
	if rec.Code != 500 || !strings.Contains(rec.Body.String(), `"codes":[152]`) {
		t.Errorf("got %d %s, want 152", rec.Code, rec.Body.String())
	}
}

func TestMT_StoresTenantFromKey(t *testing.T) {
	prov := &mockProvision{
		keys: map[string]*types.Key{"ctx-key": mtKey("ctx-key", "PROD_PKG")},
		packages: map[string]*types.Package{"PROD_PKG": {Code: "PROD_PKG", ACL: map[string]interface{}{
			"svc": map[string]interface{}{"1": map[string]interface{}{"access": false}},
		}}},
	}
	rec, ctx := runMT(t, prov, "ctx-key")
	if rec.Code != http.StatusOK {
		t.Fatalf("Status = %d %s", rec.Code, rec.Body.String())
	}
	if ctx.Tenant == nil || ctx.Tenant.Code != "MYTEN" || ctx.Tenant.ID != "tenant-123" {
		t.Errorf("tenant = %+v, want the key's tenant", ctx.Tenant)
	}
	if ctx.Controller.ServiceParams.RequiresOAuth {
		t.Error("an open service version with no API listed is public")
	}
}

// apiCheck follows the Node.js mt apiCheck and checkPermission for boolean access.
func TestAPICheck(t *testing.T) {
	acl := func(access bool, perm string, apis map[string]bool) *types.FinalACL {
		f := &types.FinalACL{Access: access, APIsPermission: perm, APIs: map[string]*types.ACLAPI{}}
		for p, a := range apis {
			f.APIs[p] = &types.ACLAPI{Access: a, Route: p}
		}
		return f
	}
	tests := []struct {
		name     string
		acl      *types.FinalACL
		path     string
		loggedIn bool
		code     int
		public   bool
	}{
		{"open, unlisted", acl(false, "", nil), "/x", false, 0, true},
		{"open, restricted, unlisted", acl(false, "restricted", nil), "/x", false, 159, true},
		{"open, restricted, listed public", acl(false, "restricted", map[string]bool{"/x": false}), "/x", false, 0, true},
		{"open, restricted, listed private, no user", acl(false, "restricted", map[string]bool{"/x": true}), "/x", false, 161, false},
		{"open, restricted, listed private, user", acl(false, "restricted", map[string]bool{"/x": true}), "/x", true, 0, false},
		{"login, no user, unlisted", acl(true, "", nil), "/x", false, 158, false},
		{"login, no user, public api", acl(true, "", map[string]bool{"/x": false}), "/x", false, 0, true},
		{"login, user, restricted unlisted", acl(true, "restricted", nil), "/x", true, 159, false},
		{"login, user, listed", acl(true, "restricted", map[string]bool{"/x": true}), "/x", true, 0, false},
	}
	for _, tt := range tests {
		params := &types.ServiceParams{ACL: tt.acl, URLInfo: &types.URLInfo{ServicePath: tt.path}}
		if code := apiCheck(params, tt.loggedIn); code != tt.code || params.IsAPIPublic != tt.public {
			t.Errorf("%s: code %d public %v, want %d %v", tt.name, code, params.IsAPIPublic, tt.code, tt.public)
		}
	}
}

func TestIsAPIPublic(t *testing.T) {
	open := &types.FinalACL{Access: false}
	login := &types.FinalACL{Access: true, APIs: map[string]*types.ACLAPI{"/pub": {Access: false}}}
	req := httptest.NewRequest("GET", "/svc/x", nil)
	if !isAPIPublic(open, "/x", req) || isAPIPublic(login, "/x", req) || !isAPIPublic(login, "/pub", req) {
		t.Error("public decision")
	}
	if isAPIPublic(nil, "/x", req) {
		t.Error("a service the package does not grant is not public")
	}
	if isAPIPublic(open, "/x", httptest.NewRequest("GET", "/svc/x?access_token=t", nil)) {
		t.Error("a token in the query string makes the API private")
	}
}

func TestGeoAllowed(t *testing.T) {
	geo := map[string]interface{}{"allow": []interface{}{"10.0.0.0/8"}, "deny": []interface{}{"10.9.9.9"}}
	if !geoAllowed(nil, "1.2.3.4") || !geoAllowed(geo, "10.1.2.3") || geoAllowed(geo, "10.9.9.9") || geoAllowed(geo, "11.0.0.1") {
		t.Error("geo deny, then allow")
	}
	empty := map[string]interface{}{}
	if !geoAllowed(empty, "1.2.3.4") || deviceCheck(empty, "curl/8.4.0") != 0 {
		t.Error("an empty geo or device is no restriction, as null")
	}
}

// Both IP families, mixed in one list: an entry of the other family does not match, an address
// entry is compared as an address, an invalid entry matches nothing.
func TestGeoAllowed_IPFamilies(t *testing.T) {
	cases := []struct {
		pattern, ip string
		want        bool
	}{
		{"2a02::1", "2a02::1", true},
		{"2A02:0:0::1", "2a02::1", true},
		{"2a02:0000::0001", "2a02::1", true},
		{"2a02::1", "2a02::2", false},
		{"2a02:1:2:3::/64", "2a02:1:2:3:4:5:6:7", true},
		{"2a02:1:2:3::/64", "2a02:1:2:4::1", false},
		{"10.0.0.1", "10.0.0.1", true},
		{"010.0.0.1", "10.0.0.1", false},
		{"10.0.0.0/8", "10.1.2.3", true},
		{"10.0.0.0/8", "2a02::1", false},
		{"10.0.0.1", "2a02::1", false},
		{"2a02::/16", "10.0.0.1", false},
		{"2a02::1", "10.0.0.1", false},
		{"::ffff:10.0.0.1", "10.0.0.1", false},
		{"garbage", "10.0.0.1", false},
		{"garbage/8", "2a02::1", false},
		{"", "10.0.0.1", false},
	}
	for _, c := range cases {
		if got := matchIPPattern(c.ip, c.pattern); got != c.want {
			t.Errorf("matchIPPattern(%q, %q) = %v", c.ip, c.pattern, got)
		}
	}

	mixed := []interface{}{"garbage", "10.0.0.0/8", "2A02:1:2:3::/64", "2001:DB8::5"}
	geo := map[string]interface{}{"allow": mixed}
	for ip, want := range map[string]bool{"10.1.2.3": true, "2a02:1:2:3::9": true, "2001:db8::5": true, "11.0.0.1": false, "2001:db8::6": false} {
		if got := geoAllowed(geo, ip); got != want {
			t.Errorf("allow %s: %v", ip, got)
		}
	}
	deny := map[string]interface{}{"deny": []interface{}{"10.0.0.0/8", "2001:db8::5"}, "allow": []interface{}{"10.0.0.0/8", "2001:db8::/32"}}
	for ip, want := range map[string]bool{"10.1.2.3": false, "2001:db8::5": false, "2001:db8::6": true, "11.0.0.1": false} {
		if got := geoAllowed(deny, ip); got != want {
			t.Errorf("deny first %s: %v", ip, got)
		}
	}

	reg := &types.RegistryData{CustomRegistry: map[string]interface{}{"gateway": map[string]interface{}{"value": map[string]interface{}{
		"mt": map[string]interface{}{"whitelist": map[string]interface{}{"ips": mixed, "acl": true, "oauth": true}},
	}}}}
	for ip, want := range map[string]bool{"10.1.2.3": true, "2001:db8:0::5": true, "2001:db8::6": false, "11.0.0.1": false} {
		if skipACL, skipOAuth := CheckMTWhitelist(reg, ip); skipACL != want || skipOAuth != want {
			t.Errorf("whitelist %s: %v %v", ip, skipACL, skipOAuth)
		}
	}
}

// =============================================================================
// MT Whitelist Tests
// =============================================================================

func TestCheckMTWhitelist_NilRegistry(t *testing.T) {
	skipACL, skipOAuth := CheckMTWhitelist(nil, "192.168.1.1")
	if skipACL || skipOAuth {
		t.Error("Nil registry should not skip anything")
	}
}

func TestCheckMTWhitelist_NoWhitelistConfig(t *testing.T) {
	regData := &types.RegistryData{}
	skipACL, skipOAuth := CheckMTWhitelist(regData, "192.168.1.1")
	if skipACL || skipOAuth {
		t.Error("No whitelist config should not skip anything")
	}
}

func (m *mockRegistryMT) OtherEnvControllerHosts(string) ([]types.HostRecord, error) {
	return nil, nil
}

func (m *mockRegistryMT) UpsertEnvController(string, string, int64, map[string]interface{}) error {
	return nil
}

func (m *mockRegistryMT) Register(registry.RegisterOptions) (interface{}, error) { return nil, nil }

func (m *mockRegistryMT) LoadByEnv(env string, reload bool) (*types.RegistryData, error) {
	return m.Get(), nil
}

func (m *mockRegistryMT) Close() {}

// A service the package does not grant answers 154 after OAuth, as in Node.js (serviceCheck).
func TestMTACL_ServiceNotInPackage(t *testing.T) {
	reg := mtRegistry()
	prov := &mockProvision{
		keys:     map[string]*types.Key{"k": mtKey("k", "PROD_PKG")},
		packages: map[string]*types.Package{"PROD_PKG": {Code: "PROD_PKG", ACL: map[string]interface{}{}}},
	}
	final := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	handler := Context(zap.NewNop(), "test")(URL(nil)(Key(prov, reg, "test")(KeyACL()(MT(prov, reg, "test")(MTACL(reg)(final))))))
	req := httptest.NewRequest("GET", "/svc/v1/test", nil)
	req.Header.Set(config.HeaderSOAJSKey, "k")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != 401 || !strings.Contains(rec.Body.String(), `"codes":[154]`) {
		t.Errorf("got %d %s, want 154", rec.Code, rec.Body.String())
	}
}

// A key without a package answers 153.
func TestMT_KeyWithoutApplicationPackage(t *testing.T) {
	prov := &mockProvision{keys: map[string]*types.Key{"k": mtKey("k", "")}}
	rec, _ := runMT(t, prov, "k")
	if rec.Code != 500 || !strings.Contains(rec.Body.String(), `"codes":[153]`) {
		t.Errorf("got %d %s, want 153", rec.Code, rec.Body.String())
	}
}

// mt.whitelist.ips entries that are not strings match no address, as in Node.js
// (mw/mt/utils.js:252-263): next to a matching entry the caller is whitelisted, alone they give
// no whitelist.
func TestMTWhitelistEntriesNotStrings(t *testing.T) {
	reg := func(ips []interface{}) *types.RegistryData {
		return &types.RegistryData{CustomRegistry: map[string]interface{}{"gateway": map[string]interface{}{"value": map[string]interface{}{
			"mt": map[string]interface{}{"whitelist": map[string]interface{}{"ips": ips, "acl": true, "oauth": true}},
		}}}}
	}
	if skipACL, skipOAuth := CheckMTWhitelist(reg([]interface{}{5.0, true, "192.0.2.10"}), "192.0.2.10"); !skipACL || !skipOAuth {
		t.Error("a matching entry next to entries that are not strings")
	}
	if skipACL, skipOAuth := CheckMTWhitelist(reg([]interface{}{5.0, true, map[string]interface{}{}}), "192.0.2.10"); skipACL || skipOAuth {
		t.Error("only entries that are not strings")
	}
}
