package jwt

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestProtectedResourceMetadata(t *testing.T) {
	p := ProtectedResource{Resource: "https://mcp.example.test/mcp", AuthorizationServer: "https://api.id.qeet.in", ScopesSupported: []string{"files:read"}}
	m, err := p.Metadata()
	if err != nil || m.Resource != p.Resource || len(m.AuthorizationServers) != 1 || m.BearerMethodsSupported[0] != "header" || m.ScopesSupported[0] != "files:read" {
		t.Fatalf("metadata %+v %v", m, err)
	}
	if got := p.MetadataURL(); got != "https://mcp.example.test/.well-known/oauth-protected-resource/mcp" {
		t.Errorf("metadata URL %q", got)
	}
	if got := (ProtectedResource{Resource: "https://mcp.example.test"}).MetadataURL(); got != "https://mcp.example.test/.well-known/oauth-protected-resource" {
		t.Errorf("metadata URL at the root %q", got)
	}
	for _, bad := range []ProtectedResource{
		{Resource: "mcp.example.test", AuthorizationServer: "https://api.id.qeet.in"},
		{Resource: "https://mcp.example.test/#tools", AuthorizationServer: "https://api.id.qeet.in"},
		{Resource: "http://mcp.example.test", AuthorizationServer: "https://api.id.qeet.in"},
		{Resource: "https://mcp.example.test", AuthorizationServer: "qeet"},
	} {
		if _, err := bad.Metadata(); !errors.Is(err, ErrInvalidResource) {
			t.Errorf("%+v: %v, want ErrInvalidResource", bad, err)
		}
	}
	if _, err := (ProtectedResource{Resource: "http://localhost:8080/mcp", AuthorizationServer: "https://api.id.qeet.in"}).Metadata(); err != nil {
		t.Errorf("http on localhost: %v", err)
	}

	w := httptest.NewRecorder()
	p.MetadataHandler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/.well-known/oauth-protected-resource/mcp", nil))
	var served map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &served); err != nil || served["resource"] != p.Resource || w.Header().Get("Content-Type") != "application/json" {
		t.Errorf("served %d %s", w.Code, w.Body.String())
	}
}

func TestWWWAuthenticate(t *testing.T) {
	for _, tc := range []struct{ metadata, scope, code, description, want string }{
		{"https://m.test/.well-known/oauth-protected-resource", "files:read", "", "", `Bearer scope="files:read", resource_metadata="https://m.test/.well-known/oauth-protected-resource"`},
		{"https://m.test/x", "", "invalid_token", `a "bad" \ one`, `Bearer error="invalid_token", error_description="a \"bad\" \\ one", resource_metadata="https://m.test/x"`},
		{"", "", "", "", "Bearer"},
	} {
		if got := WWWAuthenticate(tc.metadata, tc.scope, tc.code, tc.description); got != tc.want {
			t.Errorf("got %s, want %s", got, tc.want)
		}
	}
}

func TestProtectedResourceMiddleware(t *testing.T) {
	s := newSigner(t, "kid-1")
	js := newJWKSServer(t, s)
	clk := &clock{now: time.Now()}
	v := newTestVerifier(t, js, clk)
	p := ProtectedResource{Resource: "https://mcp.example.test", AuthorizationServer: testIssuer}
	h := p.Middleware(v, "invoices.read")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, _ := ClaimsFromContext(r.Context())
		_, _ = w.Write([]byte(c.UserID))
	}))
	call := func(auth string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/mcp", nil)
		if auth != "" {
			r.Header.Set("Authorization", auth)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	meta := `resource_metadata="https://mcp.example.test/.well-known/oauth-protected-resource"`
	if w := call("Bearer " + s.sign(t, nil, accessClaims(clk.Now()))); w.Code != http.StatusOK || w.Body.String() != "u-1" {
		t.Errorf("valid: %d %q", w.Code, w.Body.String())
	}
	if w := call(""); w.Code != http.StatusUnauthorized || w.Header().Get("WWW-Authenticate") != `Bearer scope="invoices.read", `+meta {
		t.Errorf("missing: %d %q", w.Code, w.Header().Get("WWW-Authenticate"))
	}
	if w := call("Bearer garbage"); w.Code != http.StatusUnauthorized || !strings.Contains(w.Header().Get("WWW-Authenticate"), `error="invalid_token"`) ||
		!strings.Contains(w.Header().Get("WWW-Authenticate"), meta) {
		t.Errorf("invalid: %d %q", w.Code, w.Header().Get("WWW-Authenticate"))
	}
	noScope := accessClaims(clk.Now())
	noScope["scope"] = "openid"
	if w := call("Bearer " + s.sign(t, nil, noScope)); w.Code != http.StatusForbidden || !strings.Contains(w.Header().Get("WWW-Authenticate"), `error="insufficient_scope"`) {
		t.Errorf("insufficient scope: %d %q", w.Code, w.Header().Get("WWW-Authenticate"))
	}
	js.down.Store(true)
	fresh := newTestVerifier(t, js, clk)
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("Authorization", "Bearer "+s.sign(t, nil, accessClaims(clk.Now())))
	p.Middleware(fresh)(http.NotFoundHandler()).ServeHTTP(w, r)
	if w.Code != http.StatusServiceUnavailable {
		t.Errorf("keys down: %d, want 503", w.Code)
	}
}
