package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAdminRoutesDisabledWithoutToken(t *testing.T) {
	s, _, _, _ := setupServerTest(t)
	s.adminToken = ""
	process := s.Handler()

	paths := []string{"/backup", "/cache/clear"}
	methods := []string{http.MethodGet, http.MethodPost, http.MethodHead, http.MethodPut}
	for _, path := range paths {
		for _, method := range methods {
			t.Run(method+" "+path, func(t *testing.T) {
				rec := httptest.NewRecorder()
				req := httptest.NewRequest(method, path, nil)
				req.Header.Set("Authorization", "Bearer "+testAdminToken)
				process.ServeHTTP(rec, req)
				if rec.Code != http.StatusNotFound {
					t.Fatalf("status = %d, want 404", rec.Code)
				}
				if allow := rec.Header().Get("Allow"); allow != "" {
					t.Errorf("Allow = %q, want empty", allow)
				}
			})
		}
	}
}

func TestAdminRoutesMethodNotAllowed(t *testing.T) {
	s, _, _, _ := setupServerTest(t)
	process := s.Handler()

	cases := []struct {
		method string
		path   string
		allow  string
	}{
		{http.MethodPost, "/backup", http.MethodGet},
		{http.MethodHead, "/backup", http.MethodGet},
		{http.MethodPut, "/backup", http.MethodGet},
		{http.MethodGet, "/cache/clear", http.MethodPost},
		{http.MethodHead, "/cache/clear", http.MethodPost},
		{http.MethodDelete, "/cache/clear", http.MethodPost},
	}
	for _, tc := range cases {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			process.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
			if rec.Code != http.StatusMethodNotAllowed {
				t.Fatalf("status = %d, want 405", rec.Code)
			}
			if allow := rec.Header().Get("Allow"); allow != tc.allow {
				t.Errorf("Allow = %q, want %q", allow, tc.allow)
			}
		})
	}
}

func TestAdminRoutesUnauthorized(t *testing.T) {
	s, _, _, _ := setupServerTest(t)
	process := s.Handler()

	cases := []struct {
		name   string
		method string
		path   string
		header string
	}{
		{"missing header backup", http.MethodGet, "/backup", ""},
		{"wrong scheme backup", http.MethodGet, "/backup", "Basic dXNlcjpwYXNz"},
		{"wrong token backup", http.MethodGet, "/backup", "Bearer wrong-token"},
		{"missing header cache", http.MethodPost, "/cache/clear", ""},
		{"wrong token cache", http.MethodPost, "/cache/clear", "Bearer wrong-token"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, nil)
			if tc.header != "" {
				req.Header.Set("Authorization", tc.header)
			}
			rec := httptest.NewRecorder()
			process.ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401", rec.Code)
			}
			if got := rec.Header().Get("WWW-Authenticate"); got != "Bearer" {
				t.Errorf("WWW-Authenticate = %q, want Bearer", got)
			}
		})
	}
}

func TestAdminRoutesAuthorized(t *testing.T) {
	s, _, _, _ := setupServerTest(t)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, authorizedRequest(http.MethodGet, "/backup"))
	if rec.Code != http.StatusOK {
		t.Fatalf("authorized backup status = %d, want 200", rec.Code)
	}
}
