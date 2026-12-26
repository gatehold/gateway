package provision

import (
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/bsontype"

	"github.com/gatehold/gateway/pkg/types"
)

// The documents are decoded into maps, which have no order; the order of an ACL's routes is read
// from the stored document instead (Node.js matches routes with path parameters in it).

// aclOrder is the stored order of the routes of an ACL by service: service → version → method →
// apis. Anything that is not a document is passed over; the reader decides what is read.
func aclOrder(acl bson.Raw) types.ACLOrder {
	order := types.ACLOrder{}
	for _, svc := range docElements(acl) {
		for _, ver := range docElements(svc.Value().Document()) {
			for _, method := range docElements(ver.Value().Document()) {
				apis, ok := method.Value().Document().Lookup("apis").DocumentOK()
				if !ok {
					continue
				}
				elems, _ := apis.Elements()
				routes := make([]string, 0, len(elems))
				for _, e := range elems {
					routes = append(routes, e.Key())
				}
				order[types.ACLMethod{Service: svc.Key(), Version: ver.Key(), Method: method.Key()}] = routes
			}
		}
	}
	return order
}

// docElements are the elements of doc that are documents themselves.
func docElements(doc bson.Raw) []bson.RawElement {
	elems, err := doc.Elements()
	if err != nil {
		return nil
	}
	out := elems[:0:0]
	for _, e := range elems {
		if e.Value().Type == bsontype.EmbeddedDocument {
			out = append(out, e)
		}
	}
	return out
}

// packageOrders are the stored route orders of a products document's packages for env, by code.
func packageOrders(raw bson.Raw, env string) map[string]types.ACLOrder {
	out := map[string]types.ACLOrder{}
	pkgs, ok := raw.Lookup("packages").ArrayOK()
	if !ok {
		return out
	}
	values, _ := pkgs.Values()
	for _, v := range values {
		pkg, ok := v.DocumentOK()
		if !ok {
			continue
		}
		code, ok := pkg.Lookup("code").StringValueOK()
		if !ok {
			continue
		}
		if acl, ok := pkg.Lookup("acl", env).DocumentOK(); ok {
			out[code] = aclOrder(acl)
		}
	}
	return out
}

// applicationOrders are the stored route orders of a tenants document's applications' own ACLs
// for env, by appId, in the shape appACL reads: acl[env], else the whole acl.
func applicationOrders(raw bson.Raw, env string) map[string]types.ACLOrder {
	out := map[string]types.ACLOrder{}
	apps, ok := raw.Lookup("applications").ArrayOK()
	if !ok {
		return out
	}
	values, _ := apps.Values()
	for _, v := range values {
		app, ok := v.DocumentOK()
		if !ok {
			continue
		}
		var id string
		switch idv := app.Lookup("appId"); idv.Type {
		case bsontype.ObjectID:
			id = idv.ObjectID().Hex()
		case bsontype.String:
			id = idv.StringValue()
		default:
			continue
		}
		acl, ok := app.Lookup("acl").DocumentOK()
		if !ok {
			continue
		}
		if byEnv, ok := acl.Lookup(env).DocumentOK(); ok && !versionless(byEnv) {
			acl = byEnv
		}
		out[id] = aclOrder(acl)
	}
	return out
}

// versionless: a service's ACL without versions, which appACL does not take as acl[env].
func versionless(doc bson.Raw) bool {
	for _, k := range []string{"access", "apis", "apisRegExp", "apisPermission"} {
		if _, err := doc.LookupErr(k); err == nil {
			return true
		}
	}
	return false
}
