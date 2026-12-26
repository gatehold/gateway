package urac

import (
	"reflect"
	"testing"

	"github.com/gatehold/gateway/pkg/types"
)

// The route order of merged packages follows the merge (mw/mt/lib.js mergeACLArray): _.merge keeps
// the routes already there in place and appends new ones; a copied or replacing version brings
// its own order.
func TestMergeACLOrder(t *testing.T) {
	m := func(svc, v, method string) types.ACLMethod {
		return types.ACLMethod{Service: svc, Version: v, Method: method}
	}
	ver := func(perm string, methods ...string) map[string]interface{} {
		out := map[string]interface{}{"access": true}
		if perm != "" {
			out["apisPermission"] = perm
		}
		for _, method := range methods {
			out[method] = map[string]interface{}{"apis": map[string]interface{}{}}
		}
		return out
	}
	a := &types.Package{Code: "A",
		ACL: map[string]interface{}{
			"merged":   map[string]interface{}{"1": ver("", "get")},
			"replaced": map[string]interface{}{"1": ver("", "get")},
			"kept":     map[string]interface{}{"1": ver("restricted", "get")},
		},
		Order: types.ACLOrder{
			m("merged", "1", "get"):   {"/b/:id", "/a/:id"},
			m("replaced", "1", "get"): {"/old/:id"},
			m("kept", "1", "get"):     {"/k/:id"},
		}}
	b := &types.Package{Code: "B",
		ACL: map[string]interface{}{
			"merged":   map[string]interface{}{"1": ver("", "get", "post")},
			"replaced": map[string]interface{}{"1": ver("restricted", "get")},
			"kept":     map[string]interface{}{"1": ver("", "get")},
			"added":    map[string]interface{}{"2": ver("", "get")},
		},
		Order: types.ACLOrder{
			m("merged", "1", "get"):   {"/c/:id", "/a/:id"},
			m("merged", "1", "post"):  {"/p/:id"},
			m("replaced", "1", "get"): {"/new/:id"},
			m("kept", "1", "get"):     {"/ignored/:id"},
			m("added", "2", "get"):    {"/z/:id", "/y/:id"},
		}}
	got := MergeACL([]*types.Package{a, b}).Order
	want := types.ACLOrder{
		m("merged", "1", "get"):   {"/b/:id", "/a/:id", "/c/:id"},
		m("merged", "1", "post"):  {"/p/:id"},
		m("replaced", "1", "get"): {"/new/:id"},
		m("kept", "1", "get"):     {"/k/:id"},
		m("added", "2", "get"):    {"/z/:id", "/y/:id"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("merged order:\n got %v\nwant %v", got, want)
	}
	if !reflect.DeepEqual(a.Order[m("merged", "1", "get")], []string{"/b/:id", "/a/:id"}) {
		t.Errorf("the first package's order is not changed: %v", a.Order)
	}
	if one := MergeACL([]*types.Package{b}); !reflect.DeepEqual(one.Order, b.Order) {
		t.Errorf("one package: its order: %v", one.Order)
	}
}
