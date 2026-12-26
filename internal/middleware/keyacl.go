package middleware

import (
	"net/http"
	"sort"
	"strings"

	"github.com/gatehold/gateway/pkg/lib"
	"github.com/gatehold/gateway/pkg/types"
)

// KeyACL builds the final ACL of the request from its application's or package's ACL, as the
// Node.js keyACL middleware does (mw/keyACL/index.js): the requested service version, or the latest the package
// grants, which becomes the request's version; a requested version the package does not have
// answers 154. A service the package does not grant has no final ACL; mt refuses it.
func KeyACL() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			soajsCtx := GetSOAJSContext(r.Context())
			if soajsCtx == nil || soajsCtx.Key == nil || soajsCtx.Controller == nil || soajsCtx.Controller.ServiceParams == nil {
				next.ServeHTTP(w, r)
				return
			}
			params := soajsCtx.Controller.ServiceParams
			if params.Package == nil || params.URLInfo == nil {
				next.ServeHTTP(w, r)
				return
			}
			// the application's own ACL first, then the package's, per service
			// (mw/keyACL/index.js:26-33)
			service := params.URLInfo.ServiceName
			serviceACL, _ := soajsCtx.Key.Application.ACL[service].(map[string]interface{})
			order := soajsCtx.Key.Application.ACLOrder
			if serviceACL == nil {
				serviceACL, _ = params.Package.ACL[service].(map[string]interface{})
				order = params.Package.Order
			}
			if serviceACL == nil {
				next.ServeHTTP(w, r)
				return
			}
			var versionACL map[string]interface{}
			versionKey := ""
			if params.URLInfo.ServiceVersion != "" {
				versionKey = sanitizeVersion(params.URLInfo.ServiceVersion)
				versionACL, _ = serviceACL[versionKey].(map[string]interface{})
				if versionACL == nil {
					WriteCode(w, 154)
					return
				}
			} else {
				latest := ""
				for v := range serviceACL {
					if latest == "" || lib.IsLatest(v, latest) {
						latest = v
					}
				}
				if latest != "" {
					params.URLInfo.ServiceVersion = unsanitizeVersion(latest)
					versionKey = latest
					versionACL, _ = serviceACL[latest].(map[string]interface{})
				}
			}
			method := strings.ToLower(r.Method)
			params.ACL = keyFinalACL(versionACL, method, order.Routes(service, versionKey, method))
			next.ServeHTTP(w, r)
		})
	}
}

// keyFinalACL is the final ACL of a version ACL for a method (mw/keyACL/index.js:76-96): the
// version's access, the method's apisPermission else the version's, and the method's APIs.
// stored is the stored order of the method's routes: routes with path parameters go into
// APIsRegExp in reverse stored order, as Node.js builds apisRegExp, so with the last match winning
// the first matching route in stored order applies. Routes the order does not name (none, when it
// is known) come after it, sorted.
func keyFinalACL(versionACL map[string]interface{}, method string, stored []string) *types.FinalACL {
	if versionACL == nil {
		return nil
	}
	final := &types.FinalACL{}
	final.Access, _ = versionACL["access"].(bool)
	final.APIsPermission, _ = versionACL["apisPermission"].(string)
	methodACL, _ := versionACL[method].(map[string]interface{})
	if perm, has := methodACL["apisPermission"]; has {
		final.APIsPermission, _ = perm.(string)
	}
	apis, _ := methodACL["apis"].(map[string]interface{})
	routes := storedOrder(apis, stored)
	for i := len(routes) - 1; i >= 0; i-- {
		route := routes[i]
		r, _ := apis[route].(map[string]interface{})
		api := &types.ACLAPI{Route: route}
		api.Access, _ = r["access"].(bool)
		api.Group, _ = r["group"].(string)
		if strings.Contains(route, "/:") {
			re, err := lib.PathToRegexp(route)
			if err != nil {
				continue
			}
			api.RegExp = re
			final.APIsRegExp = append(final.APIsRegExp, api)
			continue
		}
		if final.APIs == nil {
			final.APIs = map[string]*types.ACLAPI{}
		}
		final.APIs[route] = api
	}
	return final
}

// storedOrder are the routes of apis in stored order; those stored does not name come after,
// sorted, so that they never take precedence over a stored route.
func storedOrder(apis map[string]interface{}, stored []string) []string {
	known := make(map[string]bool, len(stored))
	ordered := make([]string, 0, len(apis))
	for _, route := range stored {
		if _, has := apis[route]; has && !known[route] {
			known[route] = true
			ordered = append(ordered, route)
		}
	}
	var rest []string
	for route := range apis {
		if !known[route] {
			rest = append(rest, route)
		}
	}
	sort.Strings(rest)
	return append(ordered, rest...)
}

// sanitizeVersion and unsanitizeVersion turn the first "." of a version into "x" and back, as
// versions are stored as keys (soajs.core.libs version).
func sanitizeVersion(v string) string   { return strings.Replace(v, ".", "x", 1) }
func unsanitizeVersion(v string) string { return strings.Replace(v, "x", ".", 1) }
