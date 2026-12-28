package dataschema

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson"
)

func load(t *testing.T) map[string]*Collection {
	t.Helper()
	collections, err := Load(DefaultDir())
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]*Collection{}
	for _, c := range collections {
		if byName[c.Name] != nil {
			t.Fatalf("two schemas for %s", c.Name)
		}
		byName[c.Name] = c
	}
	return byName
}

func valid(t *testing.T, c *Collection, doc string) []Problem {
	t.Helper()
	problems, err := c.ValidateJSON([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	return problems
}

func TestSchemasCompile(t *testing.T) {
	byName := load(t)
	for _, name := range []string{"environment", "infra", "resources", "custom_registry", "marketplace", "hosts",
		"controllers", "products", "tenants", "oauth_token", "users", "groups", "throttling_monitor",
		"throttling_error", "idempotency_store", "cache_store", "cache_invalidation"} {
		if byName[name] == nil {
			t.Errorf("no schema for %s", name)
		}
	}
}

// A cluster without authentication and a cluster with credentials are the same shape.
func TestResourceClusterCredentials(t *testing.T) {
	c := load(t)["resources"]
	base := `{"_id":{"$oid":"6a0e000000000000000000c1"},"name":"c","type":"cluster","category":"mongo","created":"DEV",
		"plugged":true,"shared":false,"sharedEnvs":{},"config":{"protocol":"mongodb://","servers":[{"host":"127.0.0.1","port":27017}],"URLParam":{}%s}}`
	if p := valid(t, c, fmtDoc(base, "")); p != nil {
		t.Errorf("cluster without credentials: %v", p)
	}
	if p := valid(t, c, fmtDoc(base, `,"credentials":{"username":"u","password":"p"}`)); p != nil {
		t.Errorf("cluster with credentials: %v", p)
	}
	if p := valid(t, c, fmtDoc(base, `,"credentials":{"username":""}`)); p == nil {
		t.Error("credentials without a password must not validate")
	}
}

// Shapes Node.js still reads for compatibility are refused.
func TestOldShapesRefused(t *testing.T) {
	byName := load(t)
	tests := []struct {
		collection, name, doc string
	}{
		{"products", "version-less service ACL",
			`{"_id":{"$oid":"6a0e000000000000000000a1"},"code":"P","name":"p","console":false,"packages":[{"code":"P_D","name":"d","_TTL":1,
			"aclTypeByEnv":{"dev":"granular"},"acl":{"dev":{"svc":{"access":true,"apis":{"/a":{"access":true}}}}}}]}`},
		{"products", "aclType instead of aclTypeByEnv",
			`{"_id":{"$oid":"6a0e000000000000000000a1"},"code":"P","name":"p","console":false,"packages":[{"code":"P_D","name":"d","_TTL":1,
			"aclType":"granular","acl":{"dev":{}}}]}`},
		{"environment", "dbs.clusters",
			`{"_id":{"$oid":"6a0e000000000000000000e1"},"code":"DEV","domain":"d","protocol":"http","port":80,
			"deployer":{"type":"manual","selected":"manual"},"dbs":{"config":{"prefix":""},"databases":{},"clusters":{}},"services":{}}`},
		{"oauth_token", "oauth_urac user",
			`{"_id":{"$oid":"6a0e000000000000000000ee"},"token":"c0f0000000000000000000000000000000000001","type":"accessToken",
			"clientId":"x","env":"dev","expires":{"$date":"2099-01-01T00:00:00Z"},"user":{"userId":"u","tId":"t"}}`},
		{"custom_registry", "urac dbCodes",
			`{"_id":{"$oid":"6a0e000000000000000000d1"},"name":"urac","created":"DEV","plugged":true,"shared":false,"sharedEnvs":{},
			"value":{"masterDB":"og","dbCodes":{}}}`},
	}
	for _, tt := range tests {
		if p := valid(t, byName[tt.collection], tt.doc); p == nil {
			t.Errorf("%s: %s must not validate", tt.collection, tt.name)
		}
	}
}

// An extKey's device and geo may be null, {} or allow/deny lists; {} is what soajs.multitenant
// writes for no restriction.
func TestTenantExtKeyRestrictions(t *testing.T) {
	c := load(t)["tenants"]
	base := `{"_id":{"$oid":"6a0e00000000000000000003"},"code":"T","name":"t","type":"product","console":false,"profile":{},
		"oauth":{"secret":"s","type":2,"disabled":0,"loginMode":"urac"},
		"applications":[{"appId":{"$oid":"6a0e000000000000000000a7"},"product":"P","package":"P_D","_TTL":60000,
		"keys":[{"key":"3d1e2f3a4b5c6d7e8f90a1b2c3d4e5f6","config":{},"extKeys":[{"extKey":"5bbf311a","env":"DEV","expDate":null,%s}]}]}]}`
	for _, ok := range []string{
		`"device":null,"geo":null`,
		`"device":{},"geo":{}`,
		`"device":{"allow":[{"family":"Chrome"}]},"geo":{"deny":["10.0.0.0/8"]}`,
	} {
		if p := valid(t, c, fmtDoc(base, ok)); p != nil {
			t.Errorf("%s: %v", ok, p)
		}
	}
	for _, bad := range []string{
		`"device":{"block":[]},"geo":null`,
		`"device":null,"geo":{"block":[]}`,
		`"device":[],"geo":null`,
	} {
		if p := valid(t, c, fmtDoc(base, bad)); p == nil {
			t.Errorf("%s must not validate", bad)
		}
	}
}

// Users and groups are extended by the services that own them (Connect writes lastVisit, joinedAt
// and via in an invitation): fields the gateway does not read are accepted, the ones it reads are
// still checked.
func TestUracUnknownFields(t *testing.T) {
	byName := load(t)
	user := `{"_id":{"$oid":"6a0e000000000000000000b7"},"username":"u","status":"active",
		"tenant":{"id":"6a0e00000000000000000001","code":"CONF","extra":1},"groups":[],"profile":{},%s}`
	for _, ok := range []string{
		`"config":{"allowedTenants":[{"tenant":{"id":"6a0e00000000000000000002","code":"DBTN"},"groups":["admin"],` +
			`"lastVisit":1794666000000,"joinedAt":1794666000000,"via":{"tenantId":"6a0e00000000000000000001"}}]}`,
		`"config":{"other":true},"preferences":{"theme":"dark"}`,
		`"config":{},"lastLogin":{"$date":"2026-11-17T00:00:00Z"},"locked":"no","ts":"x"`,
		`"config":{},"memberships":[{"product":"P","membership":"m","since":1}]`,
	} {
		if p := valid(t, byName["users"], fmtDoc(user, ok)); p != nil {
			t.Errorf("users %s: %v", ok, p)
		}
	}
	for _, bad := range []string{
		`"config":{"allowedTenants":[{"tenant":{"id":"6a0e00000000000000000002"},"lastVisit":1}]}`,
		`"config":{"allowedTenants":[{"groups":["admin"],"lastVisit":1}]}`,
		`"config":{"allowedTenants":[{"tenant":{"id":"6a0e00000000000000000002","code":"DBTN"},"groups":"admin"}]}`,
	} {
		if p := valid(t, byName["users"], fmtDoc(user, bad)); p == nil {
			t.Errorf("users %s must not validate", bad)
		}
	}
	group := `{"_id":{"$oid":"6a0e000000000000000000c7"},"code":"admin","tenant":{"id":"6a0e00000000000000000002","code":"DBTN","extra":1},%s}`
	if p := valid(t, byName["groups"], fmtDoc(group, `"config":{"allowedPackages":{"DSBRD":["DSBRD_DEFAULT"]},"other":1},"chat":true`)); p != nil {
		t.Errorf("groups with extra fields: %v", p)
	}
	if p := valid(t, byName["groups"], fmtDoc(group, `"config":{"allowedPackages":{"DSBRD":5}}`)); p == nil {
		t.Error("allowedPackages must stay a map of lists or strings")
	}
}

// events.mongo.retentionDays, which the gateway reads, is accepted with any value; a value
// that is not a positive number is read as the default.
func TestEventsRetentionDays(t *testing.T) {
	byName := load(t)
	doc := `{"_id":{"$oid":"6a0e000000000000000000e1"},"name":"gateway","created":"DEV","plugged":true,` +
		`"value":{"events":{"enabled":true,"sink":"mongo","mongo":{"db":"gateway","collection":"call_events","retentionDays":%s}}}}`
	for _, v := range []string{"30", "7.5", `"x"`, "null"} {
		if p := valid(t, byName["custom_registry"], strings.Replace(doc, "%s", v, 1)); p != nil {
			t.Errorf("retentionDays %s: %v", v, p)
		}
	}
	if p := valid(t, byName["custom_registry"], strings.Replace(doc, `,"retentionDays":%s`, `,"other":1`, 1)); p == nil {
		t.Error("events.mongo stays closed to unknown fields")
	}
}

// brokenFixture are the conformance fixture's documents that do not match the schema on purpose,
// with the policy that reads them (docs/data-schema/imperfect-data.md).
var brokenFixture = map[string]Policy{
	"tenants/6a0e00000000000000000004":         Tenants,        // CNFB: an extKey with device "chrome" next to a good one
	"tenants/6a0e00000000000000000005":         Tenants,        // CNFG: API access as lists of groups, restricted and not
	"products/6a0e00000000000000000098":        Products,       // CNFP: an API rule without access, a version without methods
	"marketplace/6a0e000000000000000000b4":     Marketplace,    // oauth: interConnect null
	"custom_registry/6a0e000000000000000000d4": CustomRegistry, // dashboard gateway: gotoService.monitor "on" next to events
	"groups/6a0e00000000000000000095":          Groups,         // brokenrole: allowedPackages.DSBRD a string
}

// The conformance fixture, when present, follows the schema, except the documents broken on purpose,
// which are read through their policy with findings.
func TestConformanceFixture(t *testing.T) {
	dir := filepath.Join(DefaultDir(), "..", "..", "test", "conformance", "fixture")
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	if len(files) == 0 {
		t.Skip("no conformance fixture in this tree")
	}
	byName := load(t)
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var collections bson.D
		if err := bson.UnmarshalExtJSON(raw, false, &collections); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		for _, coll := range collections {
			c := byName[coll.Key]
			if c == nil {
				t.Errorf("%s: no schema for %s", filepath.Base(f), coll.Key)
				continue
			}
			for i, doc := range coll.Value.(bson.A) {
				raw, err := bson.Marshal(doc)
				if err != nil {
					t.Fatal(err)
				}
				if policy := brokenFixture[coll.Key+"/"+DocumentID(raw)]; policy != nil {
					var out map[string]interface{}
					res := c.Read(raw, policy, &out)
					if !res.OK || len(res.Findings) == 0 {
						t.Errorf("%s %s[%d] is broken on purpose and read: %+v", filepath.Base(f), coll.Key, i, res)
					}
					continue
				}
				problems, err := c.ValidateBSON(raw)
				if err != nil {
					t.Fatal(err)
				}
				if problems != nil {
					t.Errorf("%s %s[%d]: %v", filepath.Base(f), coll.Key, i, problems)
				}
			}
		}
	}
}

func fmtDoc(format, extra string) string {
	out := ""
	for i := 0; i < len(format); i++ {
		if format[i] == '%' && i+1 < len(format) && format[i+1] == 's' {
			out += extra
			i++
			continue
		}
		out += string(format[i])
	}
	return out
}

// A kubernetes deployer names its infra account, or none: the gateway then uses its pod's own
// ServiceAccount. The namespace is required either way. (Only the deployer's problems are read:
// the document is otherwise partial.)
func TestKubernetesDeployer(t *testing.T) {
	c := load(t)["environment"]
	doc := `{"_id":{"$oid":"6a0e000000000000000000e1"},"code":"DEV","domain":"d","protocol":"http","port":80,
		"deployer":{"type":"container","selected":"container.kubernetes","container":{"kubernetes":%s}},
		"dbs":{"config":{"prefix":""},"databases":{}},"services":{}}`
	deployer := func(k8s string) []Problem {
		var out []Problem
		for _, p := range valid(t, c, fmt.Sprintf(doc, k8s)) {
			if strings.HasPrefix(p.Instance, "/deployer") {
				out = append(out, p)
			}
		}
		return out
	}
	for _, k8s := range []string{`{"id":"6a0e000000000000000000f1","namespace":"dev"}`, `{"namespace":"dev"}`} {
		if p := deployer(k8s); p != nil {
			t.Errorf("%s: %v", k8s, p)
		}
	}
	for _, k8s := range []string{`{"id":"6a0e000000000000000000f1"}`, `{"id":"not-an-id","namespace":"dev"}`, `{}`} {
		if p := deployer(k8s); p == nil {
			t.Errorf("%s must not validate", k8s)
		}
	}
}

// createdBy and modifiedBy, which the services that write a record may add, are listed in the
// closed collections' schemas: a document carrying them, well formed or not, reads with no
// findings (and so is neither logged nor listed on /schemaProblems).
func TestChangeRecordFields(t *testing.T) {
	dir := filepath.Join(DefaultDir(), "..", "..", "test", "conformance", "fixture")
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	if len(files) == 0 {
		t.Skip("no conformance fixture in this tree")
	}
	closed := map[string]bool{"tenants": true, "products": true, "environment": true, "custom_registry": true,
		"resources": true, "oauth_token": true, "marketplace": true}
	byName := load(t)
	at := bson.D{{Key: "credential", Value: "made-up-credential"}, {Key: "requestId", Value: "made-up-request"},
		{Key: "at", Value: time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)}}
	read := map[string]int{}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var collections bson.D
		if err := bson.UnmarshalExtJSON(raw, false, &collections); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		for _, coll := range collections {
			if !closed[coll.Key] {
				continue
			}
			for i, v := range coll.Value.(bson.A) {
				doc := v.(bson.D)
				if raw, _ := bson.Marshal(doc); brokenFixture[coll.Key+"/"+DocumentID(raw)] != nil {
					continue
				}
				// the document's own findings (read as it is) are its baseline; the fields add none
				plainRaw, _ := bson.Marshal(doc)
				var plainOut map[string]interface{}
				baseline := byName[coll.Key].Read(plainRaw, PolicyFor(coll.Key), &plainOut).Findings
				for _, value := range []any{at, "not an object"} {
					with := append(append(bson.D{}, doc...), bson.E{Key: "createdBy", Value: value}, bson.E{Key: "modifiedBy", Value: value})
					raw, err := bson.Marshal(with)
					if err != nil {
						t.Fatal(err)
					}
					var out map[string]interface{}
					res := byName[coll.Key].Read(raw, PolicyFor(coll.Key), &out)
					if !res.OK || !reflect.DeepEqual(res.Findings, baseline) {
						t.Errorf("%s[%d] with createdBy %v: ok %v, findings %+v", coll.Key, i, value, res.OK, res.Findings)
					}
				}
				read[coll.Key]++
			}
		}
	}
	for coll := range closed {
		if read[coll] == 0 {
			t.Errorf("no %s document in the fixture to check", coll)
		}
	}
}

// ref, the reference the service that writes tenants may add to each key and ext key, is listed
// in the tenants schema: a tenant whose keys and ext keys carry it, well formed or not, reads with
// no findings, and no key or ext key is left out for it.
func TestKeyRefFields(t *testing.T) {
	dir := filepath.Join(DefaultDir(), "..", "..", "test", "conformance", "fixture")
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	if len(files) == 0 {
		t.Skip("no conformance fixture in this tree")
	}
	c := load(t)["tenants"]
	read := 0
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var collections map[string][]map[string]interface{}
		if err := bson.UnmarshalExtJSON(raw, false, &collections); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		for i, doc := range collections["tenants"] {
			if b, _ := bson.Marshal(doc); brokenFixture["tenants/"+DocumentID(b)] != nil {
				continue
			}
			// the document's own findings (read as it is) are its baseline; ref adds none
			plainRaw, _ := bson.Marshal(doc)
			var plainOut map[string]interface{}
			baseline := c.Read(plainRaw, Tenants, &plainOut).Findings
			for _, value := range []interface{}{"made-up-ref", 7} {
				keys, exts := 0, 0
				apps, _ := doc["applications"].(bson.A)
				for _, a := range apps {
					ks, _ := a.(map[string]interface{})["keys"].(bson.A)
					for _, k := range ks {
						key := k.(map[string]interface{})
						key["ref"] = value
						keys++
						es, _ := key["extKeys"].(bson.A)
						for _, e := range es {
							e.(map[string]interface{})["ref"] = value
							exts++
						}
					}
				}
				b, err := bson.Marshal(doc)
				if err != nil {
					t.Fatal(err)
				}
				var out map[string]interface{}
				res := c.Read(b, Tenants, &out)
				if !res.OK || !reflect.DeepEqual(res.Findings, baseline) {
					t.Errorf("tenants[%d] with ref %v: ok %v, findings %+v", i, value, res.OK, res.Findings)
				}
				gotKeys, gotExts := 0, 0
				outApps, _ := out["applications"].([]interface{})
				for _, a := range outApps {
					ks, _ := a.(map[string]interface{})["keys"].([]interface{})
					for _, k := range ks {
						gotKeys++
						es, _ := k.(map[string]interface{})["extKeys"].([]interface{})
						gotExts += len(es)
					}
				}
				if gotKeys != keys || gotExts != exts {
					t.Errorf("tenants[%d] with ref %v: %d of %d keys, %d of %d ext keys read", i, value, gotKeys, keys, gotExts, exts)
				}
			}
			read++
		}
	}
	if read == 0 {
		t.Fatal("no fixture tenant read")
	}
}

// Endpoint items: src.url(s) and the secret headers, only for an apibuilder item; the environment's
// endpoints.deployed.
func TestEndpointItems(t *testing.T) {
	byName := load(t)
	item := func(src string) string {
		return `{"_id":{"$oid":"6a0e000000000000000000b9"},"name":"ext","type":"endpoint","configuration":{"port":4500},
		"src":` + src + `,"versions":[{"version":"1","extKeyRequired":true}]}`
	}
	for _, tt := range []struct {
		name, src string
		ok        bool
	}{
		{"url", `{"provider":"apibuilder","url":"https://api.example.com/base"}`, true},
		{"urls and secret headers", `{"provider":"apibuilder","url":"http://10.0.0.5:8080","secretHeader":{"name":"X-Api-Key","value":"s"},
			"urls":[{"version":"1","url":"https://v1.example.com","secretHeader":{"name":"Authorization","value":"Bearer t"}}]}`, true},
		{"another provider, no url", `{"provider":"github","owner":"o"}`, true},
		{"no url", `{"provider":"apibuilder"}`, false},
		{"not http", `{"provider":"apibuilder","url":"ftp://example.com"}`, false},
		{"no host", `{"provider":"apibuilder","url":"https:///x"}`, false},
		{"reserved header", `{"provider":"apibuilder","url":"https://a.example","secretHeader":{"name":"Host","value":"x"}}`, false},
		{"reserved header, any case", `{"provider":"apibuilder","url":"https://a.example","secretHeader":{"name":"SoajsInjectObj","value":"x"}}`, false},
		{"header name not a token", `{"provider":"apibuilder","url":"https://a.example","secretHeader":{"name":"X Key","value":"x"}}`, false},
		{"header value with a newline", `{"provider":"apibuilder","url":"https://a.example","secretHeader":{"name":"X-Key","value":"a\nb"}}`, false},
		{"empty header value", `{"provider":"apibuilder","url":"https://a.example","secretHeader":{"name":"X-Key","value":""}}`, false},
	} {
		if p := valid(t, byName["marketplace"], item(tt.src)); (p == nil) != tt.ok {
			t.Errorf("%s: valid %v, want %v: %v", tt.name, p == nil, tt.ok, p)
		}
	}
	env := func(endpoints string) string {
		return `{"_id":{"$oid":"6a0e000000000000000000e1"},"code":"DEV","domain":"d","protocol":"http","port":80,
		"deployer":{"type":"manual","selected":"manual"},"dbs":{"config":{"prefix":""},"databases":{}},"services":{},"endpoints":` + endpoints + `}`
	}
	// only the findings under /endpoints: the document is otherwise a minimal one
	endpointProblems := func(endpoints string) []Problem {
		var out []Problem
		for _, p := range valid(t, byName["environment"], env(endpoints)) {
			if strings.HasPrefix(p.Instance, "/endpoints") {
				out = append(out, p)
			}
		}
		return out
	}
	if p := endpointProblems(`{"deployed":{"ext":["1","2"]}}`); p != nil {
		t.Errorf("endpoints.deployed: %v", p)
	}
	if p := endpointProblems(`{"deployed":{"ext":"1"}}`); p == nil {
		t.Error("endpoints.deployed.<name> must be a list")
	}
}
