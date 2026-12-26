package dataschema

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// unreadText are the entries of the tests below that the Node.js matcher does not read; no finding
// may carry them.
var unreadText = []string{"10.0.0.0/33", "10.1.2.3", "garbage"}

func noEntryText(t *testing.T, findings []Finding) {
	t.Helper()
	raw, _ := json.Marshal(findings)
	for _, s := range unreadText {
		if strings.Contains(string(raw), s) {
			t.Errorf("a finding carries an entry's text: %s", raw)
		}
	}
}

// mt.whitelist.ips as Node.js reads it (mw/mt/utils.js:252-263): an entry that is not a string, or
// that the matcher does not read, matches nothing; it is kept as it is, with the rest of mt, and
// reported by its index; no finding carries the entry.
func TestCustomRegistryWhitelistEntries(t *testing.T) {
	findings, ok, out := readDoc(t, "custom_registry", CustomRegistry, fmtDoc(gatewayBase,
		`"mt":{"whitelist":{"ips":["10.0.0.0/8",5,"10.0.0.0/33",true," 10.1.2.3"],"oauth":true}}`))
	if !ok {
		t.Fatalf("read: %+v", findings)
	}
	wl := dig(out, "value", "mt", "whitelist")
	if asJSON(dig(wl, "ips")) != `["10.0.0.0/8",5,"10.0.0.0/33",true," 10.1.2.3"]` || dig(wl, "oauth") != true {
		t.Errorf("whitelist: %s", asJSON(wl))
	}
	for _, path := range []string{"/value/mt/whitelist/ips/1", "/value/mt/whitelist/ips/2", "/value/mt/whitelist/ips/3", "/value/mt/whitelist/ips/4"} {
		if !has(findings, path, ReadAsNode) {
			t.Errorf("no finding at %s: %+v", path, findings)
		}
	}
	if has(findings, "/value/mt/whitelist/ips/0", ReadAsNode) || has(findings, "/value/mt", DroppedPiece) {
		t.Errorf("a readable entry, or mt, reported: %+v", findings)
	}
	noEntryText(t, findings)

	// only entries that are not strings: kept, reported (no whitelist match: TestMTWhitelistEntriesNotStrings)
	findings, ok, out = readDoc(t, "custom_registry", CustomRegistry, fmtDoc(gatewayBase,
		`"mt":{"whitelist":{"ips":[5,true],"oauth":true}}`))
	if !ok || asJSON(dig(out, "value", "mt", "whitelist", "ips")) != `[5,true]` || dig(out, "value", "mt", "whitelist", "oauth") != true {
		t.Errorf("only entries that are not strings: %v %+v %s", ok, findings, asJSON(out))
	}
	if !has(findings, "/value/mt/whitelist/ips/0", ReadAsNode) || !has(findings, "/value/mt/whitelist/ips/1", ReadAsNode) {
		t.Errorf("findings: %+v", findings)
	}

	// readable entries only: no finding
	findings, ok, _ = readDoc(t, "custom_registry", CustomRegistry, fmtDoc(gatewayBase,
		`"mt":{"whitelist":{"ips":["10.0.0.0/8","2001:db8::/32","192.0.2.10","0x0a.1.2.3"],"oauth":true}}`))
	if !ok || len(findings) != 0 {
		t.Errorf("readable entries: %v %+v", ok, findings)
	}
}

// An extKey's geo lists: an entry that is not a string or that the Node.js matcher does not read
// matches nothing (mw/mt/utils.js:385-395); it is reported at its index, and the lists are read as
// they are.
func TestTenantGeoEntries(t *testing.T) {
	ext := `{"extKey":"5bbf311a","env":"DEV","device":null,"expDate":null,
		"geo":{"allow":["10.0.0.0/8"," 10.1.2.3",5,"2001:db8::/32"],"deny":["10.0.0.0/33","192.0.2.10",{"x":1},"garbage"]}}`
	findings, ok, out := readDoc(t, "tenants", Tenants, fmt.Sprintf(tenantBase, goodExtKey+","+ext, ""))
	if !ok {
		t.Fatalf("read: %+v", findings)
	}
	geo := dig(out, "applications", 0, "keys", 0, "extKeys", 1, "geo")
	if asJSON(geo) != `{"allow":["10.0.0.0/8"," 10.1.2.3",5,"2001:db8::/32"],"deny":["10.0.0.0/33","192.0.2.10",{"x":1},"garbage"]}` {
		t.Errorf("geo read as it is: %s", asJSON(geo))
	}
	base := "/applications/0/keys/0/extKeys/1/geo/"
	for _, p := range []string{"allow/1", "allow/2", "deny/0", "deny/2", "deny/3"} {
		if !has(findings, base+p, ReadAsNode) {
			t.Errorf("no finding at %s: %+v", base+p, findings)
		}
	}
	for _, p := range []string{"allow/0", "allow/3", "deny/1"} {
		if has(findings, base+p, ReadAsNode) {
			t.Errorf("a readable entry reported at %s", base+p)
		}
	}
	if len(findings) != 5 {
		t.Errorf("findings: %+v", findings)
	}
	noEntryText(t, findings)
}
