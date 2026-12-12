package api

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
)

// Route registration bookkeeping.
//
// The API spec is generated from this table, which is populated by the same
// calls that register the handlers. A hand-written spec drifts the moment
// someone adds an endpoint and forgets to document it; this cannot, because
// there is only one place a route can come from.

// Route describes one registered endpoint.
type Route struct {
	Method string
	Path   string
	// Auth is the protection applied: "public", "user", or an admin role list.
	Auth string
	// Summary is a short human description used in the generated spec.
	Summary string
	// Tag groups related endpoints in the spec.
	Tag string
}

// routeRecorder collects routes as they are registered.
type routeRecorder struct {
	mu     sync.Mutex
	routes []Route
}

func (rr *routeRecorder) add(r Route) {
	rr.mu.Lock()
	rr.routes = append(rr.routes, r)
	rr.mu.Unlock()
}

// Routes returns a sorted copy of the registered route table.
func (rr *routeRecorder) snapshot() []Route {
	rr.mu.Lock()
	defer rr.mu.Unlock()

	out := make([]Route, len(rr.routes))
	copy(out, rr.routes)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Path != out[j].Path {
			return out[i].Path < out[j].Path
		}
		return out[i].Method < out[j].Method
	})
	return out
}

// RouteTable exposes the registered routes, for spec generation and for the
// contract test that keeps the spec honest.
func (h *Handler) RouteTable() []Route {
	if h.routes == nil {
		return nil
	}
	return h.routes.snapshot()
}

// route wires a handler and records it in one step.
//
// Taking both together is the point: a route cannot be served without also
// being described, so the spec cannot silently omit an endpoint.
func (h *Handler) route(mux *http.ServeMux, pattern, auth, tag, summary string,
	wrap func(http.Handler) http.Handler, fn http.HandlerFunc) {

	// A role-level route is enforced from its declared level alone. Passing a
	// wrapper as well is how the declared level and the real check drifted
	// apart before (a route documented as "support_admin" that also admitted
	// analytics_admin), so it is refused at startup rather than reviewed for.
	if lvl := strings.ToLower(strings.TrimSpace(auth)); wrap != nil && lvl != "" && lvl != AuthPublic && lvl != AuthUser {
		panic(fmt.Sprintf("route %s: level %q is enforced from the declaration; pass a nil wrapper", pattern, auth))
	}
	if lvl := strings.ToLower(strings.TrimSpace(auth)); lvl != "" && lvl != AuthPublic && lvl != AuthUser {
		for _, role := range rolesFor(lvl) {
			if !knownRole(role) {
				panic(fmt.Sprintf("route %s: unknown role %q in level %q", pattern, role, auth))
			}
		}
		// Every role level says what a custom role needs to get in. A level
		// missing from the rulebook would quietly shut custom roles out.
		if _, ok := levelPermissions[lvl]; !ok && lvl != AuthAdmin {
			panic(fmt.Sprintf("route %s: level %q has no entry in levelPermissions (route_auth.go)", pattern, auth))
		}
	}

	var handler http.Handler = fn
	if wrap != nil {
		handler = wrap(fn)
	} else if authMW := h.routeAuth(auth); authMW != nil {
		handler = authMW(fn)
	}
	method, path := splitPattern(pattern)
	if strings.Contains(tag, "bible") {
		handler = h.instrumentBibleRoute(method, path, handler)
	}
	mux.Handle(pattern, handler)
	h.routes.add(Route{Method: method, Path: path, Auth: auth, Tag: tag, Summary: summary})

	// Bible routes are one contract with two compatible prefixes. Register
	// both from the same declaration so a new capability cannot silently omit
	// its /v1 alias (or the unversioned Flutter endpoint). The middleware and
	// handler are identical on both paths, including the rights/auth checks.
	if strings.Contains(tag, "bible") {
		other := "/v1" + path
		if strings.HasPrefix(path, "/v1/") {
			other = strings.TrimPrefix(path, "/v1")
		}
		mux.Handle(method+" "+other, handler)
		h.routes.add(Route{Method: method, Path: other, Auth: auth, Tag: tag, Summary: summary})
	}
}

// splitPattern breaks "GET /me/profile" into its method and path.
func splitPattern(pattern string) (method, path string) {
	parts := strings.SplitN(strings.TrimSpace(pattern), " ", 2)
	if len(parts) == 2 {
		return parts[0], strings.TrimSpace(parts[1])
	}
	return "GET", strings.TrimSpace(pattern)
}
