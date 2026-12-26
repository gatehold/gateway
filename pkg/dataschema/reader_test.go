package dataschema

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"go.mongodb.org/mongo-driver/bson"
)

// readDoc reads a document given in extended JSON through a policy.
func readDoc(t *testing.T, coll string, policy Policy, doc string) ([]Finding, bool, map[string]interface{}) {
	t.Helper()
	c := load(t)[coll]
	var d bson.D
	if err := bson.UnmarshalExtJSON([]byte(doc), false, &d); err != nil {
		t.Fatal(err)
	}
	raw, err := bson.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]interface{}
	res := c.Read(raw, policy, &out)
	return res.Findings, res.OK, out
}

func has(findings []Finding, path string, action Action) bool {
	for _, f := range findings {
		if f.Path == path && f.Action == action {
			return true
		}
	}
	return false
}

func dig(v interface{}, path ...interface{}) interface{} {
	for _, p := range path {
		switch k := p.(type) {
		case string:
			m, _ := v.(map[string]interface{})
			v = m[k]
		case int:
			l, _ := v.([]interface{})
			if k >= len(l) {
				return nil
			}
			v = l[k]
		}
	}
	return v
}

func asJSON(v interface{}) string {
	b, _ := json.Marshal(v)
	return string(b)
}

const tenantBase = `{"_id":{"$oid":"6a0e00000000000000000003"},"code":"T","name":"t","type":"product","oauth":{"secret":"s","type":2,"disabled":0},
	"applications":[{"appId":{"$oid":"6a0e000000000000000000a7"},"product":"P","package":"P_D","_TTL":60000,"keys":[
		{"key":"3d1e2f3a4b5c6d7e8f90a1b2c3d4e5f6","config":{"dev":{}},"extKeys":[%s]}]}%s]}`

const goodExtKey = `{"extKey":"5bbf311a","env":"DEV","device":null,"geo":null,"expDate":null}`

func TestTenantBadExtKeyNextToGoodOne(t *testing.T) {
	doc := fmt.Sprintf(tenantBase, `{"extKey":"5bbf311b","env":"DEV","device":"chrome","geo":null,"expDate":null},`+goodExtKey, "")
	findings, ok, out := readDoc(t, "tenants", Tenants, doc)
	if !ok {
		t.Fatalf("the tenant is read: %v", findings)
	}
	exts := dig(out, "applications", 0, "keys", 0, "extKeys").([]interface{})
	if len(exts) != 1 || dig(exts[0], "extKey") != "5bbf311a" {
		t.Errorf("only the bad extKey is left out: %s", asJSON(exts))
	}
	if !has(findings, "/applications/0/keys/0/extKeys/0/device", DroppedPiece) {
		t.Errorf("findings: %+v", findings)
	}
	for _, f := range findings {
		if f.Action == DroppedPiece && f.Piece != "/applications/0/keys/0/extKeys/0" {
			t.Errorf("piece: %+v", f)
		}
	}
}

func TestTenantUnknownFieldsAndReadings(t *testing.T) {
	doc := `{"_id":{"$oid":"6a0e00000000000000000003"},"code":"T","type":"product","locked":"yes","extra":{"a":1},
		"oauth":{"disabled":"1","pin":{"P":{"enabled":1},"Q":true}},
		"applications":[{"appId":{"$oid":"6a0e000000000000000000a7"},"product":"P","package":"P_D","_TTL":1,"note":"x",
		"keys":[{"key":"3d1e2f3a4b5c6d7e8f90a1b2c3d4e5f6","config":{},"extKeys":[{"extKey":"5bbf311a","env":"DEV","joined":1}]}]}]}`
	findings, ok, out := readDoc(t, "tenants", Tenants, doc)
	if !ok {
		t.Fatalf("read: %v", findings)
	}
	if out["locked"] != true || dig(out, "oauth", "disabled") != 1.0 {
		t.Errorf("Node.js readings: %s", asJSON(out))
	}
	// oauth.pin (PIN login, removed) is accepted as it is and not read
	if dig(out, "oauth", "pin", "P", "enabled") != 1.0 || dig(out, "oauth", "pin", "Q") != true {
		t.Errorf("oauth.pin is kept as it is: %s", asJSON(out))
	}
	for _, f := range findings {
		if strings.HasPrefix(f.Path, "/oauth/pin") {
			t.Errorf("oauth.pin has no findings: %+v", f)
		}
	}
	for _, path := range []string{"/extra", "/applications/0/note", "/applications/0/keys/0/extKeys/0/joined"} {
		if !has(findings, path, IgnoredField) {
			t.Errorf("%s is ignored: %+v", path, findings)
		}
	}
	if len(dig(out, "applications", 0, "keys", 0, "extKeys").([]interface{})) != 1 {
		t.Error("an extKey with an unknown field and no device or geo is kept: missing means no restriction")
	}
}

// An application's own ACL is read in both of the shapes Node.js reads; whatever cannot be read
// in it leaves out the application, never the override alone (the package's ACL would apply).
func TestTenantApplicationACL(t *testing.T) {
	app := func(acl string) string {
		return fmt.Sprintf(tenantBase, goodExtKey, `,{"appId":{"$oid":"6a0e000000000000000000a8"},"product":"P","package":"P_D","_TTL":1,`+acl+`"keys":[]}`)
	}
	kept := func(name, acl string) ([]Finding, map[string]interface{}) {
		t.Helper()
		findings, ok, out := readDoc(t, "tenants", Tenants, app(acl))
		if !ok || len(out["applications"].([]interface{})) != 2 {
			t.Fatalf("%s: the application is kept: %v %+v", name, ok, findings)
		}
		return findings, out
	}
	dropped := func(name, acl string) {
		t.Helper()
		findings, ok, out := readDoc(t, "tenants", Tenants, app(acl))
		if !ok || len(out["applications"].([]interface{})) != 1 || !has(findings, "/applications/1", OldShape) {
			t.Errorf("%s: the application is left out: %v %+v", name, ok, findings)
		}
	}

	_, out := kept("by environment", `"acl":{"dev":{"svc":{"1":{"access":true,"get":{"apis":{"/a":{"access":true}}}}}},"stg":{}},`)
	if dig(out, "applications", 1, "acl", "dev", "svc", "1", "get", "apis", "/a", "access") != true {
		t.Errorf("by environment: %s", asJSON(out))
	}
	_, out = kept("every environment", `"acl":{"svc":{"1":{"access":true},"1x2":{"access":false}}},`)
	if dig(out, "applications", 1, "acl", "svc", "1x2") == nil {
		t.Errorf("every environment: %s", asJSON(out))
	}
	findings, out := kept("Node.js readings", `"acl":{"dev":{"svc":{"1":{"get":{"apis":{"/a":{}}},"post":null,"apisPermission":"open"}}}},`)
	v := dig(out, "applications", 1, "acl", "dev", "svc", "1").(map[string]interface{})
	if v["access"] != false || v["post"] != nil || v["apisPermission"] != nil || dig(v, "get", "apis", "/a", "access") != false ||
		!has(findings, "/applications/1/acl/dev/svc/1/access", ReadAsNode) {
		t.Errorf("readings: %s %+v", asJSON(v), findings)
	}
	findings, out = kept("restricted API rule", `"acl":{"dev":{"svc":{"1":{"access":true,"apisPermission":"restricted","get":{"apis":{"/a":{"access":["g"]},"/b":{"access":true}}}}}}},`)
	if dig(out, "applications", 1, "acl", "dev", "svc", "1", "get", "apis", "/a") != nil || dig(out, "applications", 1, "acl", "dev", "svc", "1", "get", "apis", "/b") == nil {
		t.Errorf("under a restricted version only the API rule is left out (refused): %s %+v", asJSON(out), findings)
	}
	for _, acl := range []string{`"acl":null,`, `"acl":false,`, `"acl":"x",`} {
		findings, out := kept(acl, acl)
		if _, has := out["applications"].([]interface{})[1].(map[string]interface{})["acl"]; has || !hasAction(findings, ReadAsNode) {
			t.Errorf("%s is no override: %s %+v", acl, asJSON(out), findings)
		}
	}
	if findings, _ := kept("acl_all_env", `"acl_all_env":{"svc":{}},`); !has(findings, "/applications/1/acl_all_env", IgnoredField) {
		t.Errorf("a stored acl_all_env is not read by Node.js: %+v", findings)
	}

	for _, falsy := range []string{"null", "false", "0", `""`} {
		_, out := kept("a falsy service entry "+falsy, `"acl":{"dev":{"svc":`+falsy+`,"other":{"1":{"access":true}}},"stg":`+falsy+`},`)
		if dig(out, "applications", 1, "acl", "dev", "other") == nil {
			t.Errorf("a falsy service entry is no override, the rest is read: %s", asJSON(out))
		}
	}

	dropped("a list", `"acl":[],`)
	dropped("an entry that is not an object", `"acl":{"dev":true},`)
	dropped("a service entry by environment that is a string", `"acl":{"dev":{"svc":"x"}},`)
	dropped("a service entry by environment that is a number", `"acl":{"dev":{"svc":1,"other":{"1":{"access":true}}}},`)
	dropped("a service entry for every environment that is a string", `"acl":{"svc":"x"},`)
	dropped("a service without versions", `"acl":{"svc":{"access":true,"apis":{}}},`)
	dropped("a service without versions, by environment", `"acl":{"dev":{"svc":{"apis":{}}}},`)
	dropped("version-level apis", `"acl":{"dev":{"svc":{"1":{"access":true,"apis":{}}}}},`)
	dropped("version access as groups", `"acl":{"svc":{"1":{"access":["g"]}}},`)
	dropped("API access as groups, not restricted", `"acl":{"dev":{"svc":{"1":{"access":true,"get":{"apis":{"/a":{"access":["g"]}}}}}}},`)
	dropped("method-level apisRegExp", `"acl":{"dev":{"svc":{"1":{"access":true,"get":{"apis":{},"apisRegExp":[]}}}}},`)

	// apisPermission on a method is read, as Node.js reads it (mw/keyACL/index.js:88-93)
	findings, out = kept("method apisPermission", `"acl":{"dev":{"svc":{"1":{"access":true,"apisPermission":"restricted",
		"get":{"apis":{"/a":{"access":["g"]},"/b":{"access":true}}},"post":{"apisPermission":"open","apis":{}}}}}},`)
	if dig(out, "applications", 1, "acl", "dev", "svc", "1", "post", "apisPermission") != "open" ||
		len(findingsAt(findings, "/applications/1/acl/dev/svc/1/post")) != 0 ||
		dig(out, "applications", 1, "acl", "dev", "svc", "1", "get", "apis", "/a") != nil {
		t.Errorf("method apisPermission: %s %+v", asJSON(out), findings)
	}
}

// findingsAt are the findings at path or under it.
func findingsAt(findings []Finding, path string) []Finding {
	var out []Finding
	for _, f := range findings {
		if f.Path == path || strings.HasPrefix(f.Path, path+"/") {
			out = append(out, f)
		}
	}
	return out
}

func hasAction(findings []Finding, action Action) bool {
	for _, f := range findings {
		if f.Action == action {
			return true
		}
	}
	return false
}

func TestTenantSkippedOnlyForIdentity(t *testing.T) {
	for _, doc := range []string{
		`{"_id":{"$oid":"6a0e00000000000000000003"},"code":"t","type":"product"}`,
		`{"_id":{"$oid":"6a0e00000000000000000003"},"code":"T","type":"reseller"}`,
		`{"_id":{"$oid":"6a0e00000000000000000003"},"type":"product"}`,
	} {
		if findings, ok, _ := readDoc(t, "tenants", Tenants, doc); ok || !has(findings, findings[len(findings)-1].Path, SkippedDocument) {
			t.Errorf("%s must be skipped: %+v", doc, findings)
		}
	}
	// everything else broken: the tenant is still read, without the broken pieces
	doc := `{"_id":{"$oid":"6a0e00000000000000000003"},"code":"T","type":"client","name":5,"profile":"p","tenant":{"id":"x"},
		"oauth":{"disabled":0,"pin":{"P":{"enabled":true,"x":1}}},"applications":[{"product":"P"}]}`
	findings, ok, out := readDoc(t, "tenants", Tenants, doc)
	if !ok {
		t.Fatalf("read: %+v", findings)
	}
	if out["name"] != nil || out["profile"] != nil || out["tenant"] != nil || len(out["applications"].([]interface{})) != 0 {
		t.Errorf("the broken pieces are left out: %s", asJSON(out))
	}
}

const productBase = `{"_id":{"$oid":"6a0e000000000000000000b1"},"code":"P","name":"p","console":false,"packages":[
	{"code":"P_D","name":"d","_TTL":1,"aclTypeByEnv":{"dev":"granular"},"acl":{"dev":{%s}}}]}`

func TestProductRestrictedRuleDropped(t *testing.T) {
	acl := `"svc":{"1":{"access":true,"apisPermission":"restricted","get":{"apis":{"/a":{"access":true},"/b":{"access":true,"group":7}}}}},
		"other":{"1":{"access":false,"get":{"apis":{"/c":{"access":false}}}}}`
	findings, ok, out := readDoc(t, "products", Products, fmtDoc(productBase, acl))
	if !ok {
		t.Fatalf("read: %+v", findings)
	}
	apis := dig(out, "packages", 0, "acl", "dev", "svc", "1", "get", "apis").(map[string]interface{})
	if apis["/a"] == nil || apis["/b"] != nil || dig(out, "packages", 0, "acl", "dev", "other") == nil {
		t.Errorf("under restricted only the broken rule is left out: %s", asJSON(out))
	}
}

// Without restricted, leaving out a rule would open the API: the whole service is left out.
func TestProductUnrestrictedRuleDropsService(t *testing.T) {
	acl := `"svc":{"1":{"access":false,"get":{"apis":{"/a":{"access":true},"/b":{"access":true,"group":7}}}}},
		"other":{"1":{"access":false,"get":{"apis":{"/c":{"access":false}}}}}`
	findings, ok, out := readDoc(t, "products", Products, fmtDoc(productBase, acl))
	if !ok {
		t.Fatalf("read: %+v", findings)
	}
	if dig(out, "packages", 0, "acl", "dev", "svc") != nil || dig(out, "packages", 0, "acl", "dev", "other") == nil {
		t.Errorf("the service is left out, the others kept: %s", asJSON(out))
	}
	found := false
	for _, f := range findings {
		if f.Action == DroppedPiece && f.Piece == "/packages/0/acl/dev/svc" {
			found = true
		}
	}
	if !found {
		t.Errorf("findings: %+v", findings)
	}
}

func TestProductNodeReadings(t *testing.T) {
	acl := `"svc":{"1":{"get":{"apis":{"/a":{},"/b":{"access":"yes"}}},"post":null,"put":{},"apisPermission":"open"},
		"2":{"access":1}}`
	findings, ok, out := readDoc(t, "products", Products, fmtDoc(productBase, acl))
	if !ok {
		t.Fatalf("read: %+v", findings)
	}
	v1 := dig(out, "packages", 0, "acl", "dev", "svc", "1")
	if dig(v1, "access") != false || dig(v1, "get", "apis", "/a", "access") != false || dig(v1, "get", "apis", "/b", "access") != true {
		t.Errorf("access readings: %s", asJSON(v1))
	}
	if dig(v1, "post") != nil || asJSON(dig(v1, "put", "apis")) != "{}" || dig(v1, "apisPermission") != nil {
		t.Errorf("method and apisPermission readings: %s", asJSON(v1))
	}
	if dig(out, "packages", 0, "acl", "dev", "svc", "2", "access") != true {
		t.Errorf("a version without methods is read: %s", asJSON(out))
	}
	for _, f := range findings {
		if f.Action != ReadAsNode {
			t.Errorf("only readings: %+v", f)
		}
		if f.Rule == "" {
			t.Errorf("each reading cites Node.js: %+v", f)
		}
	}
}

func TestProductOldShapes(t *testing.T) {
	for name, acl := range map[string]string{
		"service-level apis":        `"svc":{"apis":{"/a":{"access":true}}}`,
		"service-level access":      `"svc":{"access":true}`,
		"version-level apis":        `"svc":{"1":{"access":true,"apis":{"/a":{"access":true}}}}`,
		"method-level apisRegExp":   `"svc":{"1":{"access":true,"get":{"apis":{},"apisRegExp":[]}}}`,
		"version access as groups":  `"svc":{"1":{"access":["admin"],"get":{"apis":{}}}}`,
		"api access as groups open": `"svc":{"1":{"access":false,"get":{"apis":{"/a":{"access":["admin"]}}}}}`,
	} {
		findings, ok, out := readDoc(t, "products", Products, fmtDoc(productBase, acl+`,"other":{"1":{"access":true}}`))
		if !ok || dig(out, "packages", 0, "acl", "dev", "svc") != nil || dig(out, "packages", 0, "acl", "dev", "other") == nil ||
			!has(findings, "/packages/0/acl/dev/svc", OldShape) {
			t.Errorf("%s: the service is left out as an old shape: %v %+v", name, ok, findings)
		}
	}
	// under restricted, an API rule with groups is left out alone
	findings, ok, out := readDoc(t, "products", Products, fmtDoc(productBase,
		`"svc":{"1":{"access":true,"apisPermission":"restricted","get":{"apis":{"/a":{"access":["admin"]},"/b":{"access":true}}}}}`))
	if !ok || dig(out, "packages", 0, "acl", "dev", "svc", "1", "get", "apis", "/a") != nil ||
		dig(out, "packages", 0, "acl", "dev", "svc", "1", "get", "apis", "/b") == nil || !has(findings, "/packages/0/acl/dev/svc/1/get/apis/~1a", OldShape) {
		t.Errorf("restricted: %v %+v", ok, findings)
	}
}

// apisPermission on a method is that method's, else the version's (mw/keyACL/index.js:88-93,
// mw/mt/utils.js:328-331): kept, a string as it is (only "restricted" restricts; another one is still
// the method's own, so it lifts a restricted version) and any other value as "", and it decides
// whether a broken API rule of the method is left out alone.
func TestProductMethodAPIsPermission(t *testing.T) {
	acl := `"svc":{"1":{"access":true,
		"get":{"apisPermission":"restricted","apis":{"/a":{"access":["admin"]},"/b":{"access":true}}},
		"post":{"apisPermission":true,"apis":{}}}},
		"rs":{"1":{"access":true,"apisPermission":"restricted","post":{"apisPermission":"open","apis":{}}}}`
	findings, ok, out := readDoc(t, "products", Products, fmtDoc(productBase, acl))
	if !ok {
		t.Fatalf("read: %+v", findings)
	}
	svc := dig(out, "packages", 0, "acl", "dev", "svc", "1")
	if svc == nil || has(findings, "/packages/0/acl/dev/svc", OldShape) {
		t.Fatalf("a method's apisPermission is no old shape: %s %+v", asJSON(out), findings)
	}
	if dig(svc, "get", "apisPermission") != "restricted" || dig(svc, "get", "apis", "/a") != nil || dig(svc, "get", "apis", "/b") == nil ||
		!has(findings, "/packages/0/acl/dev/svc/1/get/apis/~1a", OldShape) {
		t.Errorf("under a restricted method only the broken rule is left out: %s %+v", asJSON(svc), findings)
	}
	if dig(svc, "post", "apisPermission") != "" || !has(findings, "/packages/0/acl/dev/svc/1/post/apisPermission", ReadAsNode) {
		t.Errorf("a method apisPermission that is not a string is read as \"\": %s %+v", asJSON(svc), findings)
	}
	if dig(out, "packages", 0, "acl", "dev", "rs", "1", "post", "apisPermission") != "open" || dig(out, "packages", 0, "acl", "dev", "rs", "1", "apisPermission") != "restricted" ||
		len(findingsAt(findings, "/packages/0/acl/dev/rs")) != 0 {
		t.Errorf("\"open\" on a method stays the method's under a restricted version: %s", asJSON(out))
	}
	// a method "open" under a restricted version is not restricted: a broken rule there leaves out the service
	findings, ok, out = readDoc(t, "products", Products, fmtDoc(productBase,
		`"svc":{"1":{"access":true,"apisPermission":"restricted","post":{"apisPermission":"open","apis":{"/a":{"access":["admin"]}}}}},"other":{"1":{"access":true}}`))
	if !ok || dig(out, "packages", 0, "acl", "dev", "svc") != nil || !has(findings, "/packages/0/acl/dev/svc", OldShape) {
		t.Errorf("not restricted by its method: %v %s %+v", ok, asJSON(out), findings)
	}
}

func TestProductUnits(t *testing.T) {
	doc := `{"_id":{"$oid":"6a0e000000000000000000b1"},"code":"P","packages":[
		{"code":"P_A","_TTL":"x","acl":{}},
		{"code":"P_N","_TTL":"120000","acl":{}},
		{"code":"P_W","_TTL":true,"acl":{"dev":5}},
		{"code":"P_B","acl":"none"},
		{"code":"P_C","name":5,"acl":{"DEV":{},"dev":{"svc":{"1x0":{"access":true}},"ok":{"1":{"access":true}}}}}]}`
	findings, ok, out := readDoc(t, "products", Products, doc)
	if !ok {
		t.Fatalf("read: %+v", findings)
	}
	pkgs := out["packages"].([]interface{})
	// _TTL as Node.js uses it: a numeric string is its number, anything else reloads soon
	if len(pkgs) != 4 || dig(pkgs[0], "_TTL") != float64(UnreadableTTL) || dig(pkgs[1], "_TTL") != 120000.0 ||
		dig(pkgs[2], "_TTL") != float64(UnreadableTTL) || dig(pkgs[2], "acl", "dev") != nil {
		t.Errorf("_TTL and environment units: %s", asJSON(out))
	}
	last := pkgs[3]
	if dig(last, "code") != "P_C" || dig(last, "acl", "DEV") != nil || dig(last, "acl", "dev", "svc") != nil || dig(last, "acl", "dev", "ok") == nil {
		t.Errorf("units: %s", asJSON(out))
	}
	if findings, ok, _ := readDoc(t, "products", Products, `{"_id":{"$oid":"6a0e000000000000000000b1"},"code":"P"}`); ok {
		t.Errorf("no packages list: skipped, %+v", findings)
	}
}
