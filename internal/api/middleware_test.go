package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func corsRequest(t *testing.T, allowed []string, method, origin string) *httptest.ResponseRecorder {
	t.Helper()
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	})
	req := httptest.NewRequest(method, "/api/v1/problems", nil)
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	rec := httptest.NewRecorder()
	withCORS(next, allowed).ServeHTTP(rec, req)
	return rec
}

func TestCORS_AllowsAConfiguredOrigin(t *testing.T) {
	rec := corsRequest(t, []string{"http://a.example", "http://localhost:3000"}, http.MethodGet, "http://localhost:3000")
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:3000" {
		t.Errorf("Access-Control-Allow-Origin = %q, want http://localhost:3000", got)
	}
	if rec.Code != http.StatusTeapot {
		t.Errorf("status = %d, want the wrapped handler's %d", rec.Code, http.StatusTeapot)
	}
}

func TestCORS_OmitsTheHeaderForOtherOrigins(t *testing.T) {
	for name, allowed := range map[string][]string{
		"other origin configured": {"http://localhost:3000"},
		"nothing configured":      nil,
	} {
		t.Run(name, func(t *testing.T) {
			rec := corsRequest(t, allowed, http.MethodGet, "https://evil.example")
			if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
				t.Errorf("Access-Control-Allow-Origin = %q, want none", got)
			}
			// CORS is enforced by the browser; the request itself still runs.
			if rec.Code != http.StatusTeapot {
				t.Errorf("status = %d, want %d", rec.Code, http.StatusTeapot)
			}
		})
	}
}

func TestCORS_WildcardAllowsAnyOrigin(t *testing.T) {
	rec := corsRequest(t, []string{"*"}, http.MethodGet, "https://anywhere.example")
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Errorf("Access-Control-Allow-Origin = %q, want *", got)
	}
}

func TestCORS_PreflightIsAnsweredWithoutCallingTheHandler(t *testing.T) {
	rec := corsRequest(t, []string{"http://localhost:3000"}, http.MethodOptions, "http://localhost:3000")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNoContent)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:3000" {
		t.Errorf("Access-Control-Allow-Origin = %q, want http://localhost:3000", got)
	}
	if got := rec.Header().Get("Access-Control-Allow-Methods"); got != "GET, POST, OPTIONS" {
		t.Errorf("Access-Control-Allow-Methods = %q", got)
	}
	if got := rec.Header().Get("Access-Control-Allow-Headers"); got != "Content-Type, X-Request-ID" {
		t.Errorf("Access-Control-Allow-Headers = %q", got)
	}
}
