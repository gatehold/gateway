package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gatehold/gateway/pkg/types"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

// mcpVectors are outputs of the Node.js functions (testdata/mcp_vectors.json, made with Node.js
// 24 from soajs.core.libs mcp.fromSwagger and mw/soajsRoutes/mcp/tools.js buildCall and toolName).
func mcpVectors(t *testing.T) *omap {
	raw, err := os.ReadFile("testdata/mcp_vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	v, err := parseJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	return asOmap(v)
}

func TestFromSwagger_NodeVectors(t *testing.T) {
	for i, c := range mcpVectors(t).m["swagger"].([]interface{}) {
		vector := asOmap(c)
		got := jsStringify(fromSwagger(asOmap(vector.m["doc"])))
		want := jsStringify(vector.m["tools"])
		if got != want {
			t.Errorf("document %d\n got  %s\n want %s", i, got, want)
		}
	}
}

func TestBuildCall_NodeVectors(t *testing.T) {
	v := mcpVectors(t)
	tool := asOmap(v.m["tool"])
	for i, c := range v.m["calls"].([]interface{}) {
		vector := asOmap(c)
		want := asOmap(vector.m["call"])
		got := mcpBuildCall(tool, vector.m["args"])
		if e, ok := want.m["error"]; ok {
			if got.err != e {
				t.Errorf("call %d: error %q, want %q", i, got.err, e)
			}
			continue
		}
		if got.err != "" || got.path != want.m["path"] || got.query != want.m["query"] {
			t.Errorf("call %d: %q %q %q, want %v %v", i, got.err, got.path, got.query, want.m["path"], want.m["query"])
		}
		wantBody, hasBody := want.get("body")
		if hasBody != got.hasBody || (hasBody && jsStringify(got.body) != jsStringify(wantBody)) {
			t.Errorf("call %d: body %s, want %s", i, jsStringify(got.body), jsStringify(wantBody))
		}
	}
}

func TestToolName_NodeVectors(t *testing.T) {
	want := mcpVectors(t).m["names"].([]interface{})
	inputs := []struct {
		service string
		tool    *omap
	}{
		{"svc", newOmap().set("m", "get").set("v", "/a/:b")},
		{"svc", newOmap().set("m", "get").set("v", "/a/:b")},
		{"svc", newOmap().set("m", "get").set("v", "/a/:b")},
		{strings.Repeat("x", 70), newOmap().set("m", "get").set("v", "/")},
		{strings.Repeat("x", 70), newOmap().set("m", "get").set("v", "/")},
		{"svc", newOmap().set("m", "post").set("v", "/-x-/").set("operationId", "__op ids__")},
	}
	taken := map[string]bool{}
	for i, in := range inputs {
		if got := mcpToolName(in.service, in.tool, taken); got != want[i] {
			t.Errorf("%d: %q, want %q", i, got, want[i])
		}
	}
}

func TestOrderedValues(t *testing.T) {
	v, err := parseJSON([]byte(`{"b":1,"2":true,"a":[1.50,"x\u2028"],"10":null,"b":2e21}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := jsStringify(v); got != `{"2":true,"10":null,"b":2e+21,"a":[1.5,"x`+"\u2028"+`"]}` {
		t.Errorf("stringify %s", got)
	}
	if _, err := parseJSON([]byte(`{} x`)); err == nil {
		t.Error("trailing data")
	}
	y, err := parseYAML("b: 1\na: [x, 2.5]\nc: &x {k: v}\nd: *x\ne:\n  <<: *x\n  z: 0x10\n")
	if err != nil {
		t.Fatal(err)
	}
	if got := jsStringify(y); got != `{"b":1,"a":["x",2.5],"c":{"k":"v"},"d":{"k":"v"},"e":{"k":"v","z":16}}` {
		t.Errorf("yaml %s", got)
	}
	for f, want := range map[float64]string{1e21: "1e+21", 1.5e-7: "1.5e-7", 0.000001: "0.000001", 123456789012: "123456789012", -0.5: "-0.5"} {
		if got := jsFormatNumber(f); got != want {
			t.Errorf("%v: %s, want %s", f, got, want)
		}
	}
}

func TestMCPServe_Protocol(t *testing.T) {
	reg := &mockRegistryProxy{data: &types.RegistryData{CustomRegistry: map[string]interface{}{
		"gateway": map[string]interface{}{"value": map[string]interface{}{"mcp": map[string]interface{}{"enabled": true}}}}}}
	m := NewMCP(reg, GatewayService{Name: "controller", Version: "1"})
	ctx := &SOAJSContext{Controller: &ControllerContext{ServiceParams: &types.ServiceParams{}}, Key: mtKey("k", "P")}
	cases := []struct {
		method, body string
		status       int
		want         string
	}{
		{"GET", "", 405, `{"jsonrpc":"2.0","id":null,"error":{"code":-32600,"message":"Use POST"}}`},
		{"POST", "{", 400, `"code":-32700`},
		{"POST", "[]", 400, `Batches are not supported`},
		{"POST", `{"jsonrpc":"2.0","id":"x","method":1}`, 400, `{"jsonrpc":"2.0","id":"x","error":{"code":-32600,"message":"Invalid request"}}`},
		{"POST", `0`, 400, `{"jsonrpc":"2.0","id":0,"error"`},
		{"POST", `"s"`, 400, `{"jsonrpc":"2.0","id":null,"error"`},
		{"POST", `{"jsonrpc":"2.0","method":"notifications/initialized"}`, 202, ``},
		{"POST", `{"jsonrpc":"2.0","id":1.0,"method":"ping"}`, 200, `{"jsonrpc":"2.0","id":1,"result":{}}`},
		{"POST", `{"jsonrpc":"2.0","id":2,"method":"initialize","params":{"protocolVersion":"1999"}}`, 200, `"protocolVersion":"2025-06-18"`},
		{"POST", `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":[]}`, 200, `params.name is required`},
		{"POST", strings.Repeat(" ", mcpMaxBody+1), 413, `Request larger than 1048576 bytes`},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		m.serve(rec, httptest.NewRequest(c.method, "/soajs/mcp", strings.NewReader(c.body)), ctx)
		if rec.Code != c.status || !strings.Contains(rec.Body.String(), c.want) {
			t.Errorf("%s %.40q: %d %s", c.method, c.body, rec.Code, rec.Body.String())
		}
		if rec.Header().Get("Content-Length") == "" {
			t.Errorf("%.40q: no Content-Length", c.body)
		}
	}
	// not enabled
	reg.data.CustomRegistry = map[string]interface{}{}
	rec := httptest.NewRecorder()
	m.serve(rec, httptest.NewRequest("POST", "/soajs/mcp", nil), ctx)
	if rec.Code != 404 || !strings.Contains(rec.Body.String(), `"codes":[190]`) {
		t.Errorf("disabled: %d %s", rec.Code, rec.Body.String())
	}
}

func TestMCPAuthHelpers(t *testing.T) {
	auth := map[string]interface{}{
		"scheme":    "ftp",
		"default":   map[string]interface{}{"authorization_endpoint": "a", "token_endpoint": "t"},
		"byHost":    map[string]interface{}{"h.example": map[string]interface{}{"authorization_endpoint": "a"}},
		"byProduct": map[string]interface{}{"P": map[string]interface{}{"authorization_endpoint": "pa", "token_endpoint": "pt"}},
	}
	r := httptest.NewRequest("GET", "/x", nil)
	r.Host = "H.example"
	r.Header.Set("X-Forwarded-Proto", "https, http")
	if got := requestOrigin(r, auth); got != "https://h.example" {
		t.Errorf("origin %s", got)
	}
	prov := &mockProvision{keys: map[string]*types.Key{"k": mtKey("k", "P")}}
	prov.keys["k"].Application.Product = "P"
	if m := resolveEntry(r, prov, auth, "k", nil); m == nil || m.id != "product/P" {
		t.Errorf("by product: %+v", m)
	}
	// the host entry has no token endpoint: the default
	if m := resolveEntry(r, prov, auth, "", nil); m == nil || m.id != "default" {
		t.Errorf("by host: %+v", m)
	}
	if entryByID(r, auth, "product/P") == nil || entryByID(r, auth, "host") != nil || entryByID(r, auth, "nope") != nil {
		t.Error("entry by id")
	}
	tok := func(key interface{}) *types.AccessToken {
		return &types.AccessToken{User: map[string]interface{}{"restrictedTo": map[string]interface{}{"key": key}}, Expires: time.Now().Add(time.Hour)}
	}
	if tokenKey(tok("a")) != "a" || tokenKey(tok([]interface{}{"a"})) != "a" || tokenKey(tok([]interface{}{"a", "b"})) != "" || tokenKey(&types.AccessToken{}) != "" {
		t.Error("token key")
	}
	if got := firstQueryValue("?key=a+b&key=c", "key"); got != "a b" {
		t.Errorf("first value %q", got)
	}
}

func TestMCPToolsFromAnswer(t *testing.T) {
	parse := func(s string) interface{} {
		v, err := parseJSON([]byte(s))
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	if tools, _ := mcpToolsFromAnswer(parse(`{"result":true,"data":{"tools":[{"m":"get","v":"/x"}]}}`)); len(tools) != 1 {
		t.Error("tools")
	}
	if tools, _ := mcpToolsFromAnswer(parse(`{"result":false,"data":{"tools":[{}]}}`)); tools != nil {
		t.Error("result false")
	}
	tools, err := mcpToolsFromAnswer(parse(`{"result":true,"data":{"swagger":"swagger: '2.0'\npaths:\n  /y:\n    delete: {}\n"}}`))
	if err != nil || len(tools) != 1 || asOmap(tools[0]).m["v"] != "/y" {
		t.Errorf("swagger %v %v", tools, err)
	}
	if _, err := mcpToolsFromAnswer(parse(`{"result":true,"data":{"swagger":"a: [b"}}`)); err == nil {
		t.Error("invalid YAML")
	}
	b, _ := json.Marshal(newOmap().set("z", 1.0).set("a", "x"))
	if string(b) != `{"z":1,"a":"x"}` {
		t.Errorf("marshal %s", b)
	}
}

// mcp.products limits /soajs/mcp to given products: absent, every product; listed, works; another
// product, [] or a malformed value, the not-enabled answer byte for byte, on every method.
func TestMCPServe_Products(t *testing.T) {
	core, logs := observer.New(zap.ErrorLevel)
	reg := &mockRegistryProxy{data: &types.RegistryData{}}
	set := func(mcp map[string]interface{}) {
		reg.data.CustomRegistry = map[string]interface{}{"gateway": map[string]interface{}{"value": map[string]interface{}{"mcp": mcp}}}
	}
	m := NewMCP(reg, GatewayService{Name: "controller", Version: "1"})
	ctx := &SOAJSContext{Controller: &ControllerContext{ServiceParams: &types.ServiceParams{}}, Key: mtKey("k", "P"), Log: zap.New(core)}
	ctx.Key.Application.Product = "P"
	serve := func(body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		m.serve(rec, httptest.NewRequest("POST", "/soajs/mcp", strings.NewReader(body)), ctx)
		return rec
	}
	bodies := []string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"x","arguments":{}}}`,
	}
	reg.data.CustomRegistry = map[string]interface{}{}
	off := serve(bodies[0])
	if off.Code != 404 {
		t.Fatalf("off: %d", off.Code)
	}
	same := func(what string, rec *httptest.ResponseRecorder) {
		t.Helper()
		if rec.Code != off.Code || rec.Body.String() != off.Body.String() || rec.Header().Get("Content-Type") != off.Header().Get("Content-Type") ||
			rec.Header().Get("Content-Length") != off.Header().Get("Content-Length") {
			t.Errorf("%s: %d %s, want the off answer %d %s", what, rec.Code, rec.Body.String(), off.Code, off.Body.String())
		}
	}
	works := func(what string) {
		t.Helper()
		for _, b := range bodies {
			if rec := serve(b); rec.Code != 200 || strings.Contains(rec.Body.String(), `"codes":[190]`) {
				t.Errorf("%s %.40s: %d %s", what, b, rec.Code, rec.Body.String())
			}
		}
	}
	set(map[string]interface{}{"enabled": true})
	works("absent")
	set(map[string]interface{}{"enabled": true, "products": []interface{}{"Q", "P"}})
	works("listed")
	for name, products := range map[string]interface{}{
		"another": []interface{}{"Q"}, "case": []interface{}{"p"}, "empty": []interface{}{},
		"string": "P", "number item": []interface{}{"P", 1.0}, "null": nil, "object": map[string]interface{}{"P": true},
	} {
		set(map[string]interface{}{"enabled": true, "products": products})
		for _, b := range bodies {
			same(name, serve(b))
		}
	}
	// one error per malformed value, naming no product
	if n := logs.Len(); n != 5 {
		t.Errorf("%d errors logged, want 5", n)
	}
	for _, e := range logs.All() {
		if strings.Contains(e.Message, `"P"`) {
			t.Errorf("the log names a product: %s", e.Message)
		}
	}
}

// With mcp.products, the auth flow's metadata and 401 are not given for a key of another product.
func TestMCPAuthProducts(t *testing.T) {
	auth := map[string]interface{}{
		"default":   map[string]interface{}{"authorization_endpoint": "a", "token_endpoint": "t"},
		"byProduct": map[string]interface{}{"P": map[string]interface{}{"authorization_endpoint": "pa", "token_endpoint": "pt"}},
	}
	r := httptest.NewRequest("GET", "/x", nil)
	prov := &mockProvision{keys: map[string]*types.Key{"k": mtKey("k", "P"), "o": mtKey("o", "O")}}
	prov.keys["k"].Application.Product = "P"
	prov.keys["o"].Application.Product = "O"
	limit := func(products interface{}) map[string]interface{} {
		return map[string]interface{}{"enabled": true, "products": products}
	}
	if m := resolveEntry(r, prov, auth, "k", limit([]interface{}{"P"})); m == nil || m.id != "product/P" {
		t.Errorf("listed: %+v", m)
	}
	if m := resolveEntry(r, prov, auth, "o", limit([]interface{}{"P"})); m != nil {
		t.Errorf("another product: %+v", m)
	}
	if m := resolveEntry(r, prov, auth, "o", map[string]interface{}{"enabled": true}); m == nil || m.id != "default" {
		t.Errorf("absent: %+v", m)
	}
	if m := resolveEntry(r, prov, auth, "k", limit([]interface{}{})); m != nil {
		t.Errorf("empty: %+v", m)
	}
	if m := resolveEntry(r, prov, auth, "k", limit("P")); m != nil {
		t.Errorf("malformed: %+v", m)
	}
	// no key: today's handling
	if m := resolveEntry(r, prov, auth, "", limit([]interface{}{"O"})); m == nil || m.id != "default" {
		t.Errorf("no key: %+v", m)
	}
}

type mcpTestAwareness struct{ host string }

func (a mcpTestAwareness) GetHost(string, string) (string, error) { return a.host, nil }

// A route can opt out of the MCP tool list: a tool with "mcp": false is not in tools/list, and
// tools/call by its name answers as an unknown tool, never called.
func TestMCPToolOptOut(t *testing.T) {
	parse := func(s string) interface{} {
		v, err := parseJSON([]byte(s))
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	tools, _ := mcpToolsFromAnswer(parse(`{"result":true,"data":{"tools":[{"m":"get","v":"/a","mcp":true},{"m":"get","v":"/b","mcp":false},{"m":"get","v":"/c","mcp":"false"},{"m":"get","v":"/d","mcp":0}]}}`))
	var kept []string
	for _, x := range tools {
		kept = append(kept, str(asOmap(x).m["v"]))
	}
	if strings.Join(kept, ",") != "/a,/c,/d" {
		t.Errorf("kept %v", kept)
	}

	calls := 0
	svc := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/mcp/tools" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"result":true,"data":{"tools":[{"m":"get","v":"/users","l":"List users"},{"m":"get","v":"/secret","l":"Not a tool","mcp":false}]}}`))
			return
		}
		calls++
		w.WriteHeader(200)
	}))
	defer svc.Close()
	u, _ := url.Parse(svc.URL)
	port, _ := strconv.Atoi(u.Port())
	reg := &mockRegistryProxy{data: &types.RegistryData{
		Services:       map[string]*types.ServiceConfig{"flag": {Port: port, Maintenance: &types.RootMaintenance{Port: types.PortInfo{Type: "inherit"}}}},
		CustomRegistry: map[string]interface{}{"gateway": map[string]interface{}{"value": map[string]interface{}{"mcp": map[string]interface{}{"enabled": true}}}},
	}}
	m := NewMCP(reg, GatewayService{Name: "controller", Version: "1"})
	ctx := &SOAJSContext{Controller: &ControllerContext{ServiceParams: &types.ServiceParams{}}, Key: mtKey("k", "P"), Log: zap.NewNop(), Awareness: mcpTestAwareness{host: u.Hostname()}}
	ctx.Key.Application.ACL = map[string]interface{}{"flag": map[string]interface{}{"1": map[string]interface{}{"access": true}}}
	serve := func(body string) string {
		rec := httptest.NewRecorder()
		m.serve(rec, httptest.NewRequest("POST", "/soajs/mcp", strings.NewReader(body)), ctx)
		return rec.Body.String()
	}
	list := serve(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	if !strings.Contains(list, `"name":"flag_get_users"`) || strings.Contains(list, "secret") {
		t.Fatalf("tools/list: %s", list)
	}
	flagged := serve(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"flag_get_secret","arguments":{}}}`)
	unknown := serve(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"flag_nope","arguments":{}}}`)
	if flagged != strings.Replace(unknown, "flag_nope", "flag_get_secret", 1) || !strings.Contains(flagged, `"Unknown tool: flag_get_secret"`) {
		t.Errorf("tools/call by the flagged name: %s, an unknown one: %s", flagged, unknown)
	}
	if calls != 0 {
		t.Errorf("the service was called %d times", calls)
	}
}
