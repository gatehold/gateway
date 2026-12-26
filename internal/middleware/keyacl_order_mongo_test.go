package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
	"go.uber.org/zap"

	"github.com/gatehold/gateway/pkg/mongo"
	"github.com/gatehold/gateway/pkg/provision"
	"github.com/gatehold/gateway/pkg/types"
)

// End to end: a package stored with routes with path parameters whose stored order is the
// opposite of their alphabetical order, read through the provision loader, then keyACL. The first
// matching route in stored order applies, as Node.js builds apisRegExp in reverse stored order and
// keeps the last match (lib/apiPathParam2apiRegExp.js).
func TestKeyACLStoredRouteOrderFromMongo(t *testing.T) {
	uri := os.Getenv("MONGO_URI")
	if uri == "" {
		uri = "mongodb://127.0.0.1:27017"
	}
	client, err := mongo.Connect(options.Client().ApplyURI(uri).SetServerSelectionTimeout(2*time.Second), "conformance_route_order_test")
	if err == nil {
		err = client.Ping(context.Background())
	}
	if err != nil {
		t.Skip("no local MongoDB: " + err.Error())
	}
	defer client.Close(context.Background())
	ctx := context.Background()
	db := client.Database()
	_ = db.Drop(ctx)
	defer db.Drop(context.Background())

	route := func(access bool) bson.D { return bson.D{{Key: "access", Value: access}} }
	product := bson.D{
		{Key: "code", Value: "ORD"}, {Key: "name", Value: "order"}, {Key: "console", Value: false},
		{Key: "packages", Value: bson.A{bson.D{
			{Key: "code", Value: "ORD_A"}, {Key: "name", Value: "a"}, {Key: "_TTL", Value: int64(60000)},
			{Key: "aclTypeByEnv", Value: bson.D{{Key: "dev", Value: "granular"}}},
			{Key: "acl", Value: bson.D{{Key: "dev", Value: bson.D{{Key: "svc", Value: bson.D{{Key: "1", Value: bson.D{
				{Key: "access", Value: false},
				// stored: /:any/:id (needs a user) before /x/:id (public); alphabetically /x/:id is last
				{Key: "get", Value: bson.D{{Key: "apis", Value: bson.D{{Key: "/:any/:id", Value: route(true)}, {Key: "/x/:id", Value: route(false)}}}}},
				// stored: /-x/:id (public) before /:any/:id (needs a user); alphabetically /:any/:id is last
				{Key: "post", Value: bson.D{{Key: "apis", Value: bson.D{{Key: "/-x/:id", Value: route(false)}, {Key: "/:any/:id", Value: route(true)}}}}},
			}}}}}}}},
		}}},
	}
	if _, err := db.Collection("products").InsertOne(ctx, product); err != nil {
		t.Fatal(err)
	}
	prov := provision.NewProvision(client, zap.NewNop(), "dev")
	pkg, err := prov.GetPackageData("ORD_A")
	if err != nil || pkg == nil {
		t.Fatalf("the package: %+v %v", pkg, err)
	}

	for _, tt := range []struct{ method, path, apiPath, want string }{
		{"GET", "/svc/x/1", "/x/1", "/:any/:id"},
		{"POST", "/svc/-x/1", "/-x/1", "/-x/:id"},
	} {
		var params *types.ServiceParams
		inner := KeyACL()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			params = GetSOAJSContext(r.Context()).Controller.ServiceParams
			w.WriteHeader(200)
		}))
		handler := Context(zap.NewNop(), "dev")(URL(nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c := GetSOAJSContext(r.Context())
			c.Key = &types.Key{}
			c.Controller.ServiceParams.Package = pkg
			inner.ServeHTTP(w, r)
		})))
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(tt.method, tt.path, nil))
		if params == nil || params.ACL == nil {
			t.Fatalf("%s %s: no final ACL", tt.method, tt.path)
		}
		if api := params.ACL.API(tt.apiPath); api == nil || api.Route != tt.want {
			t.Errorf("%s %s: route %+v, want %s (the first in stored order)", tt.method, tt.path, api, tt.want)
		}
	}
}
