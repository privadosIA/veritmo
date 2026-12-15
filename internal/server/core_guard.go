package server

// core_guard.go: what keeps a web page the person visits from driving the local API (openspec harden-local-api, spec api-access-control).
//
// Two ways in that a token does not close when the server listens on loopback without one:
//   - DNS rebinding: a page on evil.example makes its name resolve to 127.0.0.1, and its requests reach the server as same-origin. The Host header
//     is the only thing that shows the difference, so on loopback only the names of this machine (and the ones the operator lists) are served.
//   - A request that needs no preflight (a form, a text/plain POST) from another origin: the browser sends it and the CORS headers only stop the page from
//     reading the answer, not the action. A write whose Origin is not this server's own nor an allowed one is refused before any handler runs.

import (
	"mime"
	"net"
	"net/http"
	"net/url"
	"strings"

	"veritmo/internal/server/api"
)

// codeMisdirected is the code of a request whose Host this server does not answer to.
const codeMisdirected = "host_not_allowed"

// listensOnLoopback says whether addr ("127.0.0.1:4666", "localhost:4666", "[::1]:4666") is reachable only from this machine. ":4666" and "0.0.0.0:4666" are not.
func listensOnLoopback(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// hostName is the name of a Host header or an address without its port, in lower case and without the brackets of an IPv6 literal.
func hostName(hostport string) string {
	h := hostport
	if host, _, err := net.SplitHostPort(hostport); err == nil {
		h = host
	}
	return strings.ToLower(strings.Trim(h, "[]"))
}

// normalizeAllowedHosts keeps the names the operator listed (a name, a name:port or an address) as lower-case names, one per entry, without empties.
func normalizeAllowedHosts(list []string) []string {
	var out []string
	for _, h := range list {
		for _, one := range strings.Split(h, ",") {
			if n := hostName(strings.TrimSpace(one)); n != "" {
				out = append(out, n)
			}
		}
	}
	return out
}

// hostGuard refuses (421) a request whose Host is not one of this machine's names or a listed one. It is on when the server listens on loopback, or when the
// operator listed names (a reverse proxy or a LAN name in front of a server that has a token): off loopback with no list the token protects the API.
func hostGuard(addr string, allowedHosts []string, next http.Handler) http.Handler {
	allowed := map[string]bool{}
	for _, h := range normalizeAllowedHosts(allowedHosts) {
		allowed[h] = true
	}
	loopback := listensOnLoopback(addr)
	if !loopback && len(allowed) == 0 {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := hostName(r.Host)
		if loopback {
			if ip := net.ParseIP(name); name == "localhost" || (ip != nil && ip.IsLoopback()) {
				next.ServeHTTP(w, r)
				return
			}
		}
		if allowed[name] {
			next.ServeHTTP(w, r)
			return
		}
		api.WriteError(w, http.StatusMisdirectedRequest, codeMisdirected, "this server does not answer to the name "+name+": use localhost, or list it with --allowed-host")
	})
}

// protectedPath says a path is a write-guarded API path: /api/, and /setup/api/ of the setup page when the server carries it (`veritmo serve` mounts it at
// /setup/). The guard of the writes from other sites and the check of the type of a body are for these paths; the token of /setup/ is asked by setupAccess.
func protectedPath(p string) bool {
	return strings.HasPrefix(p, "/api/") || strings.HasPrefix(p, "/setup/api/")
}

// crossSiteWriteGuard refuses (403) a write to /api/ (or /setup/api/) that comes from another origin than this server's own or an allowed one. GET, HEAD and OPTIONS pass (a
// foreign page can ask, it cannot read the answer: corsMiddleware gives it no headers); so does a request with no Origin and no cross-site mark (a program: curl,
// the CLI, a test).
func crossSiteWriteGuard(policy *corsPolicy, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !protectedPath(r.URL.Path) || r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}
		origin := r.Header.Get("Origin")
		if origin == "" {
			if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
				api.WriteError(w, http.StatusForbidden, api.CodeForbidden, "a write from another site is not accepted")
				return
			}
			next.ServeHTTP(w, r)
			return
		}
		if u, err := url.Parse(origin); err == nil && u.Host != "" && strings.EqualFold(u.Host, r.Host) {
			next.ServeHTTP(w, r)
			return
		}
		if policy.allowed(origin) {
			next.ServeHTTP(w, r)
			return
		}
		policy.rejected(origin, r)
		api.WriteError(w, http.StatusForbidden, api.CodeForbidden, "a write from the origin "+origin+" is not accepted: list it with --cors-origin")
	})
}

// bodyNeedsPreflight is the guard of the bodies of writes: a body that arrives as text/plain or as a form is what a page sends WITHOUT a preflight (they are the
// types a browser puts on a string and on a form), so it is refused (415) before a handler reads it as JSON. A JSON body (application/json), an upload (multipart or
// the file's own type) or no body at all go through; a body with no type is not refused because a browser leaves a file of an unknown kind without one, and a page
// on another origin cannot send it anyway (crossSiteWriteGuard). The handlers decode JSON whatever the type says, which is why the rule is here and not in each.
func bodyNeedsPreflight(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		default:
			next.ServeHTTP(w, r)
			return
		}
		if !protectedPath(r.URL.Path) || r.ContentLength == 0 || r.Body == nil || r.Body == http.NoBody {
			next.ServeHTTP(w, r)
			return
		}
		media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		switch media {
		case "text/plain", "application/x-www-form-urlencoded":
			api.WriteError(w, http.StatusUnsupportedMediaType, api.CodeInvalid, "the body must say what it is: send Content-Type: application/json (or multipart/form-data for a file)")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// localOnly lets a handler answer only the person at this machine: when the server has an access token, whoever got here has shown it; without one the
// request must come from a loopback address and not through a proxy (a proxy on the same machine would make every visitor look local).
func (s *Server) localOnly(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.auth.enabled && !isLocalRequest(r) {
			api.WriteError(w, http.StatusForbidden, api.CodeForbidden, "this is only done from the machine where Veritmo is installed, or with the access token")
			return
		}
		next(w, r)
	}
}

// isLocalRequest says whether the connection comes from a loopback address and carries no mark of a proxy.
func isLocalRequest(r *http.Request) bool {
	for _, h := range []string{"X-Forwarded-For", "Forwarded", "X-Real-Ip"} {
		if r.Header.Get(h) != "" {
			return false
		}
	}
	ip := net.ParseIP(remoteHost(r))
	return ip != nil && ip.IsLoopback()
}
