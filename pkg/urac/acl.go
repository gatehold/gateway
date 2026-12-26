package urac

import "github.com/gatehold/gateway/pkg/types"

// ACL is the user's ACL, merged from the packages its groups allow: acl for the gateway's
// environment and acl_all_env by environment (mw/mt/lib.js mergeACLArray).
type ACL struct {
	ACL       map[string]interface{}
	ACLAllEnv map[string]interface{}
	// Order is the stored order of ACL's routes, merged as the routes are.
	Order types.ACLOrder
}

// MergeACL merges package ACLs as Node.js mergeACLArray does. One package is taken as is. For
// several, service versions are merged in package order: a restricted version only merges into a
// restricted one and replaces any other, a version that is not restricted never changes a
// restricted one. The route order follows: a copied or replacing version brings its own, and in a
// merge (_.merge) the routes already there keep their place and new ones are appended.
func MergeACL(packages []*types.Package) *ACL {
	if len(packages) == 1 {
		if packages[0] == nil {
			return nil
		}
		return &ACL{ACL: packages[0].ACL, ACLAllEnv: packages[0].ACLAllEnv, Order: packages[0].Order}
	}
	out := &ACL{}
	first := true
	for _, p := range packages {
		if first || out.ACL == nil {
			out.ACL = deepCopyMap(p.ACL)
			out.Order = copyOrder(p.Order)
			first = false
			continue
		}
		if out.Order == nil {
			out.Order = types.ACLOrder{}
		}
		mergeServices(out.ACL, p.ACL, out.Order, p.Order)
	}
	first = true
	for _, p := range packages {
		if first || out.ACLAllEnv == nil {
			out.ACLAllEnv = deepCopyMap(p.ACLAllEnv)
			first = false
			continue
		}
		for env, services := range p.ACLAllEnv {
			current, ok := out.ACLAllEnv[env].(map[string]interface{})
			if !ok {
				out.ACLAllEnv[env] = deepCopy(services)
				continue
			}
			s, _ := services.(map[string]interface{})
			mergeServices(current, s, nil, nil)
		}
	}
	return out
}

// mergeServices merges add's services into acl; order and addOrder are their route orders (nil
// for the ACL by environment, which keyACL does not read), order updated as acl is.
func mergeServices(acl, add map[string]interface{}, order, addOrder types.ACLOrder) {
	for name, service := range add {
		current, ok := acl[name].(map[string]interface{})
		if !ok {
			acl[name] = deepCopy(service)
			takeOrder(order, addOrder, name, "")
			continue
		}
		versions, _ := service.(map[string]interface{})
		for v, version := range versions {
			cur, ok := current[v].(map[string]interface{})
			if !ok {
				current[v] = deepCopy(version)
				takeOrder(order, addOrder, name, v)
				continue
			}
			ver, _ := version.(map[string]interface{})
			curRestricted := cur["apisPermission"] == "restricted"
			if ver["apisPermission"] == "restricted" {
				if curRestricted {
					current[v] = lodashMerge(cur, deepCopy(ver))
					mergeOrder(order, addOrder, name, v)
				} else {
					current[v] = deepCopy(ver)
					takeOrder(order, addOrder, name, v)
				}
				continue
			}
			if !curRestricted {
				current[v] = lodashMerge(cur, deepCopy(ver))
				mergeOrder(order, addOrder, name, v)
			}
		}
	}
}

// takeOrder sets order's routes of a service (version "": every version), or of one version, to
// add's: the service or version was copied from add, or replaced by it.
func takeOrder(order, add types.ACLOrder, service, version string) {
	if order == nil {
		return
	}
	for k := range order {
		if k.Service == service && (version == "" || k.Version == version) {
			delete(order, k)
		}
	}
	for k, routes := range add {
		if k.Service == service && (version == "" || k.Version == version) {
			order[k] = append([]string(nil), routes...)
		}
	}
}

// mergeOrder is the route order of a version _.merge-d with add's: the routes already there keep
// their place, new ones are appended in add's order.
func mergeOrder(order, add types.ACLOrder, service, version string) {
	if order == nil {
		return
	}
	for k, routes := range add {
		if k.Service != service || k.Version != version {
			continue
		}
		merged := append([]string(nil), order[k]...)
		seen := make(map[string]bool, len(merged))
		for _, r := range merged {
			seen[r] = true
		}
		for _, r := range routes {
			if !seen[r] {
				seen[r] = true
				merged = append(merged, r)
			}
		}
		order[k] = merged
	}
}

func copyOrder(o types.ACLOrder) types.ACLOrder {
	if o == nil {
		return nil
	}
	out := make(types.ACLOrder, len(o))
	for k, routes := range o {
		out[k] = append([]string(nil), routes...)
	}
	return out
}

// lodashMerge is _.merge for JSON values: objects merge key by key and arrays index by index,
// recursively; any other source value replaces the destination.
func lodashMerge(dst, src interface{}) interface{} {
	switch s := src.(type) {
	case map[string]interface{}:
		d, ok := dst.(map[string]interface{})
		if !ok {
			d = map[string]interface{}{}
		}
		for k, v := range s {
			d[k] = lodashMerge(d[k], v)
		}
		return d
	case []interface{}:
		d, ok := dst.([]interface{})
		if !ok {
			d = []interface{}{}
		}
		for i, v := range s {
			if i < len(d) {
				d[i] = lodashMerge(d[i], v)
			} else {
				d = append(d, lodashMerge(nil, v))
			}
		}
		return d
	}
	// null, as any other value, replaces the destination; only undefined is skipped by _.merge,
	// and a key absent from the source is never visited
	return src
}

func deepCopy(v interface{}) interface{} {
	switch t := v.(type) {
	case map[string]interface{}:
		return deepCopyMap(t)
	case []interface{}:
		out := make([]interface{}, len(t))
		for i, e := range t {
			out[i] = deepCopy(e)
		}
		return out
	}
	return v
}

func deepCopyMap(m map[string]interface{}) map[string]interface{} {
	if m == nil {
		return nil
	}
	out := make(map[string]interface{}, len(m))
	for k, v := range m {
		out[k] = deepCopy(v)
	}
	return out
}
