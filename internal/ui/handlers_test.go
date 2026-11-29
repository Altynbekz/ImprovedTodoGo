package ui

import (
	"Altyn/projectOne/internal/api"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHomeUnauthenticatedRendersAuthSplitScreen(t *testing.T) {
	h := NewHandler(&api.ApiConfig{SecretKey: "test-secret"})
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("got status %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Sign in to your index.") {
		t.Fatal("expected auth login heading in rendered HTML")
	}
	if !strings.Contains(body, "htmx.org") {
		t.Fatal("expected HTMX script in rendered HTML")
	}
	if !strings.Contains(body, "/assets/editorial-still.jpg") {
		t.Fatal("expected editorial still-life image in rendered HTML")
	}
}

func TestProtectedUIRouteSetsHXRedirectOn401(t *testing.T) {
	h := NewHandler(&api.ApiConfig{SecretKey: "test-secret"})
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)

	req := httptest.NewRequest(http.MethodGet, "/ui/tasks", nil)
	req.Header.Set("HX-Request", "true")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("got status %d, want %d", rec.Code, http.StatusUnauthorized)
	}
	if got := rec.Header().Get("HX-Redirect"); got != "/" {
		t.Fatalf("got HX-Redirect %q, want %q", got, "/")
	}
}
