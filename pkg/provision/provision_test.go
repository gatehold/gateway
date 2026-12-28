package provision

import (
	"encoding/json"
	"sync"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.uber.org/zap"

	"github.com/gatehold/gateway/pkg/dataschema"
	"github.com/gatehold/gateway/pkg/types"
)

func newTestProvision() *MongoProvision {
	return &MongoProvision{
		logger:     zap.NewNop(),
		env:        "dev",
		keys:       map[string]*keyEntry{},
		packages:   map[string]*packageEntry{},
		oauths:     map[string]*types.TenantOauth{},
		codes:      map[string]string{},
		tenantKeys: map[string]map[string]bool{},
	}
}

func tenantFixture(t *testing.T, expDate string) *tenantDoc {
	t.Helper()
	raw := `{"_id":"6a0e00000000000000000001","code":"CONF","name":"Conf","type":"client","locked":false,"profile":{},
		"tenant":{"id":"6a0e00000000000000000009","code":"MAIN"},
		"oauth":{"secret":"s","type":2,"disabled":0,"loginMode":"urac"},
		"applications":[{"appId":"6a0e000000000000000000a2","product":"CONF","package":"CONF_DEFAULT","_TTL":60000,
		"keys":[{"key":"k1","config":{"dev":{"conform":{"a":1}},"stg":{"x":1}},
		"extKeys":[{"extKey":"e1","env":"DEV","device":null,"geo":null,"expDate":null},
		           {"extKey":"e2","env":"DEV","device":null,"geo":null,"expDate":` + expDate + `}]}]}]}`
	var d tenantDoc
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		t.Fatal(err)
	}
	return &d
}

// An extKey's ref is carried on when it is a string, for call events; any other value is read
// as none, and the tenant is read all the same.
func TestKeyDataRef(t *testing.T) {
	raw := `{"_id":"6a0e00000000000000000001","code":"CONF","name":"Conf","type":"product","locked":false,"profile":{},
		"oauth":{"secret":"s","type":2,"disabled":0,"loginMode":"urac"},
		"applications":[{"appId":"6a0e000000000000000000a2","product":"CONF","package":"CONF_DEFAULT","_TTL":60000,
		"keys":[{"key":"k1","config":{},
		"extKeys":[{"extKey":"e1","ref":"ext_00000000000000e1","env":"DEV","device":null,"geo":null,"expDate":null},
		           {"extKey":"e2","ref":7,"env":"DEV","device":null,"geo":null,"expDate":null},
		           {"extKey":"e3","env":"DEV","device":null,"geo":null,"expDate":null}]}]}]}`
	var d tenantDoc
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		t.Fatal(err)
	}
	p := newTestProvision()
	now := time.Now().UnixMilli()
	p.ingestTenant(&d, now, nil)
	entry := p.keys["k1"]
	if entry == nil {
		t.Fatal("the key was not read")
	}
	for extKey, want := range map[string]string{"e1": "ext_00000000000000e1", "e2": "", "e3": ""} {
		k := keyData(entry, extKey, now)
		if k == nil {
			t.Fatalf("%s did not resolve", extKey)
		}
		if k.ExtKeyRef != want {
			t.Errorf("%s: ref %q, want %q", extKey, k.ExtKeyRef, want)
		}
	}
}

func TestKeyData(t *testing.T) {
	p := newTestProvision()
	past := time.Now().Add(-time.Hour).UnixMilli()
	p.ingestTenant(tenantFixture(t, jsonInt(past)), time.Now().UnixMilli(), nil)
	entry := p.keys["k1"]
	now := time.Now().UnixMilli()

	k := keyData(entry, "e1", now)
	if k == nil {
		t.Fatal("a listed extKey without expDate resolves")
	}
	if k.Config["conform"] == nil || k.Config["x"] != nil {
		t.Errorf("config must be the key's config for the environment: %v", k.Config)
	}
	if k.Tenant.Main == nil || k.Tenant.Main.Code != "MAIN" {
		t.Error("a sub-tenant carries its main tenant")
	}
	if k.Application.Package != "CONF_DEFAULT" || k.Env != "DEV" {
		t.Errorf("unexpected key %+v", k)
	}
	if keyData(entry, "e2", now) != nil {
		t.Error("an extKey past its expDate must not resolve (S2)")
	}
	if keyData(entry, "unlisted", now) != nil {
		t.Error("an extKey that is not one of the key's extKeys must not resolve (S2)")
	}
	k.Tenant.Code = "CHANGED"
	if keyData(entry, "e1", now).Tenant.Code != "CONF" {
		t.Error("each call returns a new value (S7)")
	}

	p2 := newTestProvision()
	p2.ingestTenant(tenantFixture(t, "0"), now, nil)
	if keyData(p2.keys["k1"], "e2", now) == nil {
		t.Error("an expDate of 0 never expires, as in Node.js")
	}
	if p2.oauths["6a0e00000000000000000001"].Disabled != 0 || p2.codes["6a0e00000000000000000001"] != "CONF" {
		t.Error("tenant oauth and code are cached")
	}
}

// A tenant whose extKey has device and geo as {} decodes through the data schema and its key
// resolves; {} is no restriction, as null.
func TestKeyDataEmptyRestrictions(t *testing.T) {
	doc := `{"_id":{"$oid":"6a0e00000000000000000003"},"code":"CNFE","name":"e","type":"product","console":false,"profile":{},
		"oauth":{"secret":"s","type":2,"disabled":0,"loginMode":"urac"},
		"applications":[{"appId":{"$oid":"6a0e000000000000000000a7"},"product":"CONF","package":"CONF_DEFAULT","_TTL":60000,
		"keys":[{"key":"3d1e2f3a4b5c6d7e8f90a1b2c3d4e5f6","config":{"dev":{"conform":{}}},
		"extKeys":[{"extKey":"5bbf311a","env":"DEV","device":{},"geo":{},"expDate":null}]}]}]}`
	var d bson.D
	if err := bson.UnmarshalExtJSON([]byte(doc), false, &d); err != nil {
		t.Fatal(err)
	}
	raw, err := bson.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	schema, err := schemaFor("tenants")
	if err != nil {
		t.Fatal(err)
	}
	var tenant tenantDoc
	if res := schema.Read(raw, dataschema.Tenants, &tenant); !res.OK || len(res.Findings) != 0 {
		t.Fatalf("device and geo {} must decode: %+v", res)
	}
	p := newTestProvision()
	now := time.Now().UnixMilli()
	p.ingestTenant(&tenant, now, nil)
	k := keyData(p.keys["3d1e2f3a4b5c6d7e8f90a1b2c3d4e5f6"], "5bbf311a", now)
	if k == nil {
		t.Fatal("the extKey resolves")
	}
	if len(k.Device) != 0 || len(k.Geo) != 0 {
		t.Errorf("device and geo carry no rules: %v %v", k.Device, k.Geo)
	}
}

// Requests change what provision returns (servicesConfig merges, ACL shaping); concurrently, under
// -race, and the cache stays as loaded.
func TestReturnedValuesDoNotShareTheCache(t *testing.T) {
	p := newTestProvision()
	now := time.Now().UnixMilli()
	p.ingestTenant(tenantFixture(t, "null"), now, nil)
	var prod productDoc
	if err := json.Unmarshal([]byte(`{"packages":[{"code":"P_A","_TTL":0,"acl":{"dev":{"svc":{"1":{"access":true,"get":{"apis":{"/a":{"access":true}}}}}}}}]}`), &prod); err != nil {
		t.Fatal(err)
	}
	p.packages = packageEntries(&prod, "dev", "", now)

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			p.mu.RLock()
			k := keyData(p.keys["k1"], "e1", time.Now().UnixMilli())
			p.mu.RUnlock()
			k.Config["merged"] = i
			k.Config["conform"].(map[string]interface{})["a"] = i
			k.Tenant.Profile["x"] = i
			k.Tenant.Main.Code = "CHANGED"

			pkg, err := p.GetPackageData("P_A")
			if err != nil {
				t.Error(err)
				return
			}
			pkg.ACL["svc"].(map[string]interface{})["1"].(map[string]interface{})["access"] = false
			delete(pkg.ACLAllEnv, "dev")
		}(i)
	}
	wg.Wait()

	k := keyData(p.keys["k1"], "e1", time.Now().UnixMilli())
	if _, ok := k.Config["merged"]; ok || k.Config["conform"].(map[string]interface{})["a"] != float64(1) {
		t.Errorf("the cached key config changed: %v", k.Config)
	}
	if len(k.Tenant.Profile) != 0 || k.Tenant.Main.Code != "MAIN" {
		t.Error("the cached tenant changed")
	}
	pkg, _ := p.GetPackageData("P_A")
	if pkg.ACL["svc"].(map[string]interface{})["1"].(map[string]interface{})["access"] != true || pkg.ACLAllEnv["dev"] == nil {
		t.Error("the cached package ACL changed")
	}
}

func jsonInt(v int64) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func TestPackageEntries(t *testing.T) {
	var prod productDoc
	if err := json.Unmarshal([]byte(`{"packages":[
		{"code":"P_A","_TTL":1000,"acl":{"dev":{"svc":{"1":{"access":true,"get":{"apis":{}}}}},"stg":{"other":{}}}},
		{"code":"P_B","_TTL":0,"acl":{"stg":{}}}]}`), &prod); err != nil {
		t.Fatal(err)
	}
	entries := packageEntries(&prod, "dev", "", 5)
	if len(entries) != 2 {
		t.Fatalf("got %d packages", len(entries))
	}
	a := entries["P_A"].pkg
	if a.ACL["svc"] == nil || a.ACL["other"] != nil || a.ACLAllEnv["stg"] == nil || a.TTL != 1000 {
		t.Errorf("acl must be the environment's, acl_all_env the whole: %+v", a)
	}
	if entries["P_B"].pkg.ACL != nil {
		t.Error("a package without an ACL in the environment has none")
	}
	if only := packageEntries(&prod, "dev", "P_B", 5); len(only) != 1 || only["P_B"] == nil {
		t.Error("a code limits the packages taken")
	}
}

// An application's acl is read for the gateway's environment as soajs.core provision getKeyFromDb
// reads it: acl[env] unless it is itself a service's ACL without versions, else the whole acl.
func TestAppACL(t *testing.T) {
	svc := map[string]interface{}{"1": map[string]interface{}{"access": true}}
	byEnv := map[string]interface{}{"dev": map[string]interface{}{"svc": svc}, "stg": map[string]interface{}{}}
	if acl, all := appACL(byEnv, "dev"); acl["svc"] == nil || all["stg"] == nil {
		t.Errorf("by environment: %v %v", acl, all)
	}
	if acl, _ := appACL(byEnv, "stg"); acl == nil || len(acl) != 0 {
		t.Errorf("an empty environment ACL is the environment's: %v", acl)
	}
	if acl, all := appACL(byEnv, "prod"); acl["dev"] == nil || all["dev"] == nil {
		t.Errorf("no entry for the environment: the whole acl: %v", acl)
	}
	whole := map[string]interface{}{"dev": map[string]interface{}{"access": true}, "svc": svc}
	if acl, _ := appACL(whole, "dev"); acl["svc"] == nil {
		t.Errorf("an entry with access is a service's ACL, so the whole acl applies: %v", acl)
	}
	if acl, all := appACL(nil, "dev"); acl != nil || all != nil {
		t.Error("no acl, no override")
	}
}

// A key carries its application's ACL for the environment, a copy on every call.
func TestKeyDataApplicationACL(t *testing.T) {
	d := tenantFixture(t, "null")
	d.Applications[0].ACL = map[string]interface{}{"dev": map[string]interface{}{"svc": map[string]interface{}{"1": map[string]interface{}{"access": true}}}}
	p := newTestProvision()
	now := time.Now().UnixMilli()
	p.ingestTenant(d, now, nil)
	k := keyData(p.keys["k1"], "e1", now)
	if k.Application.ACL["svc"] == nil || k.Application.ACLAllEnv["dev"] == nil {
		t.Fatalf("the application ACL for dev, and as stored: %+v", k.Application)
	}
	delete(k.Application.ACL, "svc")
	delete(k.Application.ACLAllEnv, "dev")
	if again := keyData(p.keys["k1"], "e1", now); again.Application.ACL["svc"] == nil || again.Application.ACLAllEnv["dev"] == nil {
		t.Error("each call returns a new value (S7)")
	}
	plain := newTestProvision()
	plain.ingestTenant(tenantFixture(t, "null"), now, nil)
	if k := keyData(plain.keys["k1"], "e1", now); k.Application.ACL != nil || k.Application.ACLAllEnv != nil {
		t.Error("no acl, no override")
	}
}
