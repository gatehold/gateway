package dataschema

import (
	"testing"

	"go.mongodb.org/mongo-driver/bson"
)

// TestCustomRegistryMCPProducts: mcp.products survives the reader with the schema the gateway
// embeds and runs with. A registry field the schema does not declare is dropped at run time
// ("ignored field"), so each new field needs its schema in the same change and a test like this.
func TestCustomRegistryMCPProducts(t *testing.T) {
	schemas, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	read := func(products string) ([]Finding, map[string]interface{}) {
		t.Helper()
		var d bson.D
		if err := bson.UnmarshalExtJSON([]byte(fmtDoc(gatewayBase, `"mcp":{"enabled":true,"products":`+products+`}`)), false, &d); err != nil {
			t.Fatal(err)
		}
		raw, err := bson.Marshal(d)
		if err != nil {
			t.Fatal(err)
		}
		var out map[string]interface{}
		res := schemas["custom_registry"].Read(raw, PolicyFor("custom_registry"), &out)
		if !res.OK {
			t.Fatalf("%s: not read: %+v", products, res.Findings)
		}
		return res.Findings, out
	}
	for products, want := range map[string]string{`["CONF"]`: `["CONF"]`, `["CONF","B"]`: `["CONF","B"]`, `[]`: `[]`} {
		findings, out := read(products)
		if got := asJSON(dig(out, "value", "mcp", "products")); got != want || len(findings) != 0 {
			t.Errorf("%s: products %s, findings %+v", products, got, findings)
		}
	}
	// a value of the wrong shape drops the whole mcp block, so MCP is off: never every product
	for _, products := range []string{`null`, `"CONF"`, `[5]`, `[""]`, `{}`} {
		findings, out := read(products)
		if dig(out, "value", "mcp") != nil || len(findings) != 1 || findings[0].Piece != "/value/mcp" {
			t.Errorf("%s: mcp %s, findings %+v", products, asJSON(dig(out, "value", "mcp")), findings)
		}
	}
}
