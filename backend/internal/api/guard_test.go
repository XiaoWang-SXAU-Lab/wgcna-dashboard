package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCrossSiteGuardBlocksWritesFromOtherSites(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	h := CrossSiteGuard(ok)
	cases := []struct {
		name, method string
		headers      map[string]string
		want         int
	}{
		{"cross-site post", "POST", map[string]string{"Sec-Fetch-Site": "cross-site"}, 403},
		{"foreign origin post", "POST", map[string]string{"Origin": "https://evil.example"}, 403},
		{"same-origin post", "POST", map[string]string{"Origin": "http://127.0.0.1:8080"}, 200},
		{"no browser headers post", "POST", nil, 200},
		{"cross-site get allowed", "GET", map[string]string{"Sec-Fetch-Site": "cross-site"}, 200},
	}
	for _, c := range cases {
		req := httptest.NewRequest(c.method, "http://127.0.0.1:8080/api/x", nil)
		for k, v := range c.headers {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s: got %d want %d", c.name, rec.Code, c.want)
		}
	}
}
