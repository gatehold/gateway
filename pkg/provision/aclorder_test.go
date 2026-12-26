package provision

import (
	"reflect"
	"testing"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"

	"github.com/gatehold/gateway/pkg/types"
)

func orderDoc(t *testing.T, d bson.D) bson.Raw {
	t.Helper()
	b, err := bson.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// apis is a method's apis in the order given, each route public.
func apis(routes ...string) bson.D {
	d := bson.D{}
	for _, r := range routes {
		d = append(d, bson.E{Key: r, Value: bson.D{{Key: "access", Value: false}}})
	}
	return d
}

func TestPackageOrders(t *testing.T) {
	m := func(svc, v, method string) types.ACLMethod {
		return types.ACLMethod{Service: svc, Version: v, Method: method}
	}
	doc := orderDoc(t, bson.D{{Key: "code", Value: "P"}, {Key: "packages", Value: bson.A{
		bson.D{{Key: "code", Value: "P_A"}, {Key: "acl", Value: bson.D{
			{Key: "stg", Value: bson.D{{Key: "svc", Value: bson.D{{Key: "1", Value: bson.D{{Key: "get", Value: bson.D{{Key: "apis", Value: apis("/s/:id")}}}}}}}}},
			{Key: "dev", Value: bson.D{{Key: "svc", Value: bson.D{{Key: "1x2", Value: bson.D{
				{Key: "access", Value: true},
				{Key: "get", Value: bson.D{{Key: "apis", Value: apis("/x/:id", "/:any/:id", "/a")}}},
				{Key: "post", Value: bson.D{{Key: "apisPermission", Value: "restricted"}, {Key: "apis", Value: apis("/:any/:id", "/x/:id")}}},
				{Key: "put", Value: "not a method"},
			}}}}}},
		}}},
		bson.D{{Key: "code", Value: "P_B"}, {Key: "acl", Value: "none"}},
		"not a package",
	}}})
	got := packageOrders(doc, "dev")
	want := map[string]types.ACLOrder{"P_A": {
		m("svc", "1x2", "get"):  {"/x/:id", "/:any/:id", "/a"},
		m("svc", "1x2", "post"): {"/:any/:id", "/x/:id"},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("package orders:\n got %v\nwant %v", got, want)
	}
}

func TestApplicationOrders(t *testing.T) {
	m := func(svc, v, method string) types.ACLMethod {
		return types.ACLMethod{Service: svc, Version: v, Method: method}
	}
	id1, id2 := primitive.NewObjectID(), primitive.NewObjectID()
	version := func(routes ...string) bson.D {
		return bson.D{{Key: "1", Value: bson.D{{Key: "get", Value: bson.D{{Key: "apis", Value: apis(routes...)}}}}}}
	}
	doc := orderDoc(t, bson.D{{Key: "code", Value: "T"}, {Key: "applications", Value: bson.A{
		// by environment
		bson.D{{Key: "appId", Value: id1}, {Key: "acl", Value: bson.D{{Key: "dev", Value: bson.D{{Key: "svc", Value: version("/b/:id", "/a/:id")}}}}}},
		// for every environment
		bson.D{{Key: "appId", Value: id2}, {Key: "acl", Value: bson.D{{Key: "svc", Value: version("/d/:id", "/c/:id")}}}},
		// without an acl
		bson.D{{Key: "appId", Value: "plain"}},
	}}})
	got := applicationOrders(doc, "dev")
	want := map[string]types.ACLOrder{
		id1.Hex(): {m("svc", "1", "get"): {"/b/:id", "/a/:id"}},
		id2.Hex(): {m("svc", "1", "get"): {"/d/:id", "/c/:id"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("application orders:\n got %v\nwant %v", got, want)
	}
}
