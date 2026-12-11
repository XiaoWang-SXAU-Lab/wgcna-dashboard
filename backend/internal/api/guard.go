package api

import (
	"net/http"
	"net/url"
)

// CrossSiteGuard rejects state-changing browser requests that come from another
// site. The local API binds to 127.0.0.1 but any web page the user visits can
// still send simple form POSTs to it, so writes must be same-origin. Requests
// without browser metadata (CLI tools, plugins) are not affected, and read-only
// methods are never blocked.
func CrossSiteGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
		default:
			if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
				http.Error(w, "cross-site request rejected", http.StatusForbidden)
				return
			}
			if origin := r.Header.Get("Origin"); origin != "" {
				u, err := url.Parse(origin)
				if err != nil || u.Host != r.Host || (u.Scheme != "http" && u.Scheme != "https") {
					http.Error(w, "origin rejected", http.StatusForbidden)
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}
