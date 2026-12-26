package types

import "regexp"

// FinalACL is the ACL of the requested service version for the request's method, as the Node.js
// keyACL middleware builds it (finalAcl): the version's access and apisPermission, and its APIs
// for the method, those with path parameters ("/:") as regular expressions.
type FinalACL struct {
	// Access is true when the service version needs a logged-in user.
	Access bool
	// APIsPermission is "restricted" when only the listed APIs are allowed.
	APIsPermission string
	APIs           map[string]*ACLAPI
	APIsRegExp     []*ACLAPI
}

// ACLOrder is the stored order of an ACL's API routes, by service, version (as stored, such as
// "1" or "1x2") and method: the maps the ACL is decoded into have no order, and the order decides
// which route with path parameters applies when several match.
type ACLOrder map[ACLMethod][]string

// ACLMethod names one method of one service version of an ACL.
type ACLMethod struct {
	Service, Version, Method string
}

// Routes are the routes of a method in stored order; nil when the order is not known.
func (o ACLOrder) Routes(service, version, method string) []string {
	if o == nil {
		return nil
	}
	return o[ACLMethod{Service: service, Version: version, Method: method}]
}

// ACLAPI is one API of a FinalACL.
type ACLAPI struct {
	// Access is true when the API needs a logged-in user.
	Access bool
	Group  string
	Route  string
	RegExp *regexp.Regexp
}

// API finds the ACL of an API path: an exact route, else the last route in APIsRegExp whose
// expression matches, as the Node.js mt checks do. APIsRegExp is in reverse stored order, as
// Node.js builds apisRegExp (lib/apiPathParam2apiRegExp.js), so the first matching route in
// stored order wins.
func (f *FinalACL) API(path string) *ACLAPI {
	if f == nil {
		return nil
	}
	if api, ok := f.APIs[path]; ok {
		return api
	}
	var found *ACLAPI
	for _, api := range f.APIsRegExp {
		if api.RegExp.MatchString(path) {
			found = api
		}
	}
	return found
}
