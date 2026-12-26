package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gatehold/gateway/pkg/types"
	"go.uber.org/zap"
)

func keyACLPackage() *types.Package {
	return &types.Package{Code: "P_D", ACL: map[string]interface{}{
		"orders": map[string]interface{}{
			"1": map[string]interface{}{"access": false},
			"10": map[string]interface{}{
				"access":         true,
				"apisPermission": "restricted",
				"get": map[string]interface{}{"apis": map[string]interface{}{
					"/list":      map[string]interface{}{"access": false, "group": "Orders"},
					"/order/:id": map[string]interface{}{"access": true},
				}},
			},
			"9": map[string]interface{}{"access": false},
		},
	}}
}

func runKeyACL(t *testing.T, method, uri string) (*httptest.ResponseRecorder, *types.ServiceParams) {
	t.Helper()
	return runKeyACLWith(t, &types.Key{}, method, uri)
}

func runKeyACLWith(t *testing.T, key *types.Key, method, uri string) (*httptest.ResponseRecorder, *types.ServiceParams) {
	t.Helper()
	return runKeyACLPackage(t, key, keyACLPackage(), method, uri)
}

func runKeyACLPackage(t *testing.T, key *types.Key, pkg *types.Package, method, uri string) (*httptest.ResponseRecorder, *types.ServiceParams) {
	t.Helper()
	var params *types.ServiceParams
	inner := KeyACL()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		params = GetSOAJSContext(r.Context()).Controller.ServiceParams
		w.WriteHeader(200)
	}))
	handler := Context(zap.NewNop(), "dev")(URL(nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := GetSOAJSContext(r.Context())
		ctx.Key = key
		ctx.Controller.ServiceParams.Package = pkg
		inner.ServeHTTP(w, r)
	})))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(method, uri, nil))
	return rec, params
}

func TestKeyACLLatestVersion(t *testing.T) {
	rec, params := runKeyACL(t, "GET", "/orders/list")
	if rec.Code != 200 || params.URLInfo.ServiceVersion != "10" {
		t.Fatalf("the latest version the package grants (10 > 9): %d %q", rec.Code, params.URLInfo.ServiceVersion)
	}
	acl := params.ACL
	if !acl.Access || acl.APIsPermission != "restricted" {
		t.Errorf("version access and apisPermission: %+v", acl)
	}
	if api := acl.API("/list"); api == nil || api.Access || api.Group != "Orders" {
		t.Errorf("exact route: %+v", api)
	}
	if api := acl.API("/order/42"); api == nil || !api.Access {
		t.Error("a route with a path parameter matches as an expression")
	}
	if acl.API("/order/42/x") != nil || acl.API("/other") != nil {
		t.Error("unlisted paths have no API ACL")
	}
}

func TestKeyACLRequestedVersion(t *testing.T) {
	rec, params := runKeyACL(t, "POST", "/orders/v9/list")
	if rec.Code != 200 || params.ACL == nil || params.ACL.Access || params.ACL.APIs != nil {
		t.Errorf("version 9, no APIs for post: %d %+v", rec.Code, params.ACL)
	}
	rec, _ = runKeyACL(t, "GET", "/orders/v2/list")
	if rec.Code != 401 || !strings.Contains(rec.Body.String(), `"codes":[154]`) {
		t.Errorf("a version the package does not have answers 154: %d %s", rec.Code, rec.Body.String())
	}
}

func TestKeyACLServiceNotInPackage(t *testing.T) {
	rec, params := runKeyACL(t, "GET", "/payments/v1/x")
	if rec.Code != 200 || params.ACL != nil {
		t.Error("a service the package does not grant has no final ACL; mt refuses it")
	}
}

// An application's own ACL overrides the package's per service (mw/keyACL/index.js:26-33): a
// service it lists is read from it alone, narrower or wider; any other falls back to the package.
func TestKeyACLApplicationACL(t *testing.T) {
	key := &types.Key{Application: types.KeyApplication{ACL: map[string]interface{}{
		"orders": map[string]interface{}{
			"9": map[string]interface{}{"access": true, "apisPermission": "restricted",
				"get": map[string]interface{}{"apis": map[string]interface{}{"/list": map[string]interface{}{"access": true}}}},
		},
		"payments": map[string]interface{}{"2": map[string]interface{}{"access": true}},
	}}}
	rec, params := runKeyACLWith(t, key, "GET", "/orders/list")
	if rec.Code != 200 || params.URLInfo.ServiceVersion != "9" || params.ACL == nil || !params.ACL.Access {
		t.Fatalf("the application's latest version (9), not the package's (10): %d %q %+v", rec.Code, params.URLInfo.ServiceVersion, params.ACL)
	}
	if api := params.ACL.API("/list"); api == nil || !api.Access || params.ACL.API("/order/42") != nil {
		t.Errorf("only the application's APIs: %+v", params.ACL)
	}
	if rec, _ := runKeyACLWith(t, key, "GET", "/orders/v10/list"); rec.Code != 401 || !strings.Contains(rec.Body.String(), `"codes":[154]`) {
		t.Errorf("a version only the package has answers 154: %d %s", rec.Code, rec.Body.String())
	}
	if rec, params := runKeyACLWith(t, key, "GET", "/payments/x"); rec.Code != 200 || params.ACL == nil || !params.ACL.Access || params.URLInfo.ServiceVersion != "2" {
		t.Errorf("a service the package does not grant, granted by the application: %d %+v", rec.Code, params.ACL)
	}
	only := &types.Key{Application: types.KeyApplication{ACL: map[string]interface{}{}}}
	if _, params := runKeyACLWith(t, only, "GET", "/orders/list"); params.ACL == nil || params.URLInfo.ServiceVersion != "10" {
		t.Errorf("a service the application does not list falls back to the package: %+v", params.ACL)
	}
}

// apisPermission on a method is the method's, else the version's, in both directions
// (mw/keyACL/index.js:88-93, mw/mt/utils.js:328-331): a method value that is not "restricted"
// ("open", or "" for what the reader read as "") lifts a restricted version for that method.
func TestKeyFinalACLMethodAPIsPermission(t *testing.T) {
	listed := map[string]interface{}{"apis": map[string]interface{}{"/listed": map[string]interface{}{"access": false}}}
	with := func(m map[string]interface{}, perm interface{}) map[string]interface{} {
		out := map[string]interface{}{"apis": m["apis"]}
		if perm != nil {
			out["apisPermission"] = perm
		}
		return out
	}
	tests := []struct {
		name    string
		version map[string]interface{}
		method  string
		path    string
		code    int
	}{
		{"restricted method, version not, unlisted", map[string]interface{}{"access": false, "get": listed, "post": with(listed, "restricted")}, "post", "/unlisted", 159},
		{"restricted method, version not, listed", map[string]interface{}{"access": false, "get": listed, "post": with(listed, "restricted")}, "post", "/listed", 0},
		{"restricted method, another method unlisted", map[string]interface{}{"access": false, "get": listed, "post": with(listed, "restricted")}, "get", "/unlisted", 0},
		{"open method, restricted version, unlisted", map[string]interface{}{"access": false, "apisPermission": "restricted", "get": listed, "post": with(listed, "open")}, "post", "/unlisted", 0},
		{"open method, restricted version, another method unlisted", map[string]interface{}{"access": false, "apisPermission": "restricted", "get": listed, "post": with(listed, "")}, "get", "/unlisted", 159},
		{"\"\" method, restricted version, unlisted", map[string]interface{}{"access": false, "apisPermission": "restricted", "post": with(listed, "")}, "post", "/unlisted", 0},
		{"restricted version, method without one, unlisted", map[string]interface{}{"access": false, "apisPermission": "restricted", "post": listed}, "post", "/unlisted", 159},
	}
	for _, tt := range tests {
		params := &types.ServiceParams{ACL: keyFinalACL(tt.version, tt.method, nil), URLInfo: &types.URLInfo{ServicePath: tt.path}}
		if code := apiCheck(params, false); code != tt.code {
			t.Errorf("%s: code %d, want %d", tt.name, code, tt.code)
		}
	}
}

// Routes with path parameters that both match: the first in stored order applies, as Node.js
// builds apisRegExp in reverse stored order and keeps the last match (lib/apiPathParam2apiRegExp.js).
func TestKeyFinalACLStoredOrder(t *testing.T) {
	version := map[string]interface{}{"access": false, "get": map[string]interface{}{"apis": map[string]interface{}{
		"/:any/:id": map[string]interface{}{"access": true},
		"/x/:id":    map[string]interface{}{"access": false},
		"/x/list":   map[string]interface{}{"access": false},
	}}}
	for _, tt := range []struct {
		name   string
		stored []string
		want   string
	}{
		{"/:any/:id stored first", []string{"/:any/:id", "/x/:id", "/x/list"}, "/:any/:id"},
		{"/x/:id stored first", []string{"/x/list", "/x/:id", "/:any/:id"}, "/x/:id"},
		{"a route the order does not name comes after it", []string{"/x/:id"}, "/x/:id"},
		{"no order: sorted, the first wins", nil, "/:any/:id"},
	} {
		final := keyFinalACL(version, "get", tt.stored)
		if api := final.API("/x/1"); api == nil || api.Route != tt.want {
			t.Errorf("%s: %+v, want %s", tt.name, api, tt.want)
		}
		if api := final.API("/x/list"); api == nil || api.Route != "/x/list" {
			t.Errorf("%s: an exact route first: %+v", tt.name, api)
		}
	}
}

// keyACL takes the order of the ACL it reads: the application's when its own ACL has the service,
// else the package's, for the version it chose.
func TestKeyACLStoredOrder(t *testing.T) {
	apis := func() map[string]interface{} {
		return map[string]interface{}{"access": false, "get": map[string]interface{}{"apis": map[string]interface{}{
			"/:any/:id": map[string]interface{}{"access": true},
			"/x/:id":    map[string]interface{}{"access": false},
		}}}
	}
	anyFirst := []string{"/:any/:id", "/x/:id"}
	xFirst := []string{"/x/:id", "/:any/:id"}
	pkg := &types.Package{Code: "P_D", ACL: map[string]interface{}{"svc": map[string]interface{}{"1x2": apis()}},
		Order: types.ACLOrder{{Service: "svc", Version: "1x2", Method: "get"}: anyFirst}}
	_, params := runKeyACLPackage(t, &types.Key{}, pkg, "GET", "/svc/x/1")
	if api := params.ACL.API("/x/1"); api == nil || api.Route != "/:any/:id" || params.URLInfo.ServiceVersion != "1.2" {
		t.Errorf("the package's order: %+v %q", api, params.URLInfo.ServiceVersion)
	}
	_, params = runKeyACLPackage(t, &types.Key{}, pkg, "GET", "/svc/v1.2/x/1")
	if api := params.ACL.API("/x/1"); api == nil || api.Route != "/:any/:id" {
		t.Errorf("the package's order, version requested: %+v", api)
	}
	key := &types.Key{Application: types.KeyApplication{
		ACL:      map[string]interface{}{"svc": map[string]interface{}{"1x2": apis()}},
		ACLOrder: types.ACLOrder{{Service: "svc", Version: "1x2", Method: "get"}: xFirst},
	}}
	_, params = runKeyACLPackage(t, key, pkg, "GET", "/svc/x/1")
	if api := params.ACL.API("/x/1"); api == nil || api.Route != "/x/:id" {
		t.Errorf("the application's order: %+v", api)
	}
}

// The user's ACL is matched in its stored order too (mw/mt/utils.js:320-336).
func TestUracFinalACLStoredOrder(t *testing.T) {
	acl := map[string]interface{}{"svc": map[string]interface{}{"1": map[string]interface{}{"access": false,
		"get": map[string]interface{}{"apis": map[string]interface{}{
			"/:any/:id": map[string]interface{}{"access": true},
			"/x/:id":    map[string]interface{}{"access": false},
		}}}}}
	for stored, want := range map[string]string{"/:any/:id": "/:any/:id", "/x/:id": "/x/:id"} {
		other := "/x/:id"
		if stored == other {
			other = "/:any/:id"
		}
		order := types.ACLOrder{{Service: "svc", Version: "1", Method: "get"}: {stored, other}}
		params := &types.ServiceParams{URLInfo: &types.URLInfo{ServiceName: "svc"}}
		final := uracFinalACL(acl, order, params, "get")
		if api := final.API("/x/1"); api == nil || api.Route != want || params.URLInfo.ServiceVersion != "1" {
			t.Errorf("%s stored first: %+v %q", stored, api, params.URLInfo.ServiceVersion)
		}
	}
}
