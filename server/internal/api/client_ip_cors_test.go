package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientIPIgnoresSpoofedForwardedFor(t *testing.T) {
	defer trustedProxyHops.Store(trustedProxyHops.Load())
	cases := []struct {
		name, remote, xff string
		hops              int32
		want              string
	}{
		{"direct public peer ignores header", "203.0.113.9:5000", "1.2.3.4", 1, "203.0.113.9"},
		{"behind one proxy takes rightmost", "10.0.0.5:5000", "6.6.6.6, 198.51.100.7", 1, "198.51.100.7"},
		{"behind two proxies", "10.0.0.5:5000", "6.6.6.6, 198.51.100.7, 10.0.0.9", 2, "198.51.100.7"},
		{"hops zero ignores header", "10.0.0.5:5000", "198.51.100.7", 0, "10.0.0.5"},
		{"garbage entry falls back to peer", "127.0.0.1:5000", "not-an-ip", 1, "127.0.0.1"},
		{"no header", "10.0.0.5:5000", "", 1, "10.0.0.5"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			trustedProxyHops.Store(tc.hops)
			r := httptest.NewRequest("GET", "/", nil)
			r.RemoteAddr = tc.remote
			if tc.xff != "" {
				r.Header.Set("X-Forwarded-For", tc.xff)
			}
			if got := clientIP(r); got != tc.want {
				t.Fatalf("clientIP = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCORSOnlyAdmitsListedOriginsInProduction(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	allowed := map[string]bool{"https://iconfess.app": true}

	get := func(prod bool, origin string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/me", nil)
		r.Header.Set("Origin", origin)
		SecurityHeadersMiddleware(ok, prod, allowed).ServeHTTP(rec, r)
		return rec
	}

	if got := get(true, "https://evil.example").Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("production reflected an unlisted origin: %q", got)
	}
	if got := get(true, "https://iconfess.app").Header().Get("Access-Control-Allow-Origin"); got != "https://iconfess.app" {
		t.Fatalf("production refused a listed origin: %q", got)
	}
	if got := get(false, "http://localhost:3000").Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:3000" {
		t.Fatalf("development should reflect the origin, got %q", got)
	}
	if got := get(false, "http://localhost:3000").Header().Get("Access-Control-Allow-Credentials"); got != "" {
		t.Fatalf("credentials must not be advertised for bearer-token auth, got %q", got)
	}
}
