package jwt

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
)

// ProtectedResource describes a service protected by Qeet ID, such as an MCP server, for the RFC 9728
// metadata MCP clients read to find Qeet ID (MCP authorization, revision 2025-11-25).
type ProtectedResource struct {
	// Resource is the service's canonical URL: the RFC 8707 resource its organization registered.
	Resource string
	// AuthorizationServer is Qeet ID's issuer, the issuer of its discovery document.
	AuthorizationServer string
	// ScopesSupported, ResourceName and ResourceDocumentation are optional.
	ScopesSupported       []string
	ResourceName          string
	ResourceDocumentation string
}

// ResourceMetadata is RFC 9728 protected resource metadata.
type ResourceMetadata struct {
	Resource               string   `json:"resource"`
	AuthorizationServers   []string `json:"authorization_servers"`
	BearerMethodsSupported []string `json:"bearer_methods_supported"`
	ScopesSupported        []string `json:"scopes_supported,omitempty"`
	ResourceName           string   `json:"resource_name,omitempty"`
	ResourceDocumentation  string   `json:"resource_documentation,omitempty"`
}

// ErrInvalidResource reports a ProtectedResource whose Resource or AuthorizationServer isn't usable.
var ErrInvalidResource = errors.New("jwt: a protected resource is an absolute https URL without a fragment, with Qeet ID's issuer as its authorization server")

// Metadata returns the resource's RFC 9728 metadata, or ErrInvalidResource.
func (p ProtectedResource) Metadata() (*ResourceMetadata, error) {
	u, err := url.Parse(p.Resource)
	local := err == nil && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1")
	if err != nil || !u.IsAbs() || u.Host == "" || strings.Contains(p.Resource, "#") || (u.Scheme != "https" && (u.Scheme != "http" || !local)) {
		return nil, ErrInvalidResource
	}
	if as, err := url.Parse(p.AuthorizationServer); err != nil || !as.IsAbs() || as.Host == "" {
		return nil, ErrInvalidResource
	}
	return &ResourceMetadata{
		Resource:               p.Resource,
		AuthorizationServers:   []string{p.AuthorizationServer},
		BearerMethodsSupported: []string{"header"},
		ScopesSupported:        p.ScopesSupported,
		ResourceName:           p.ResourceName,
		ResourceDocumentation:  p.ResourceDocumentation,
	}, nil
}

// MetadataURL is where the metadata is served (RFC 9728 section 3.1): the resource's origin,
// "/.well-known/oauth-protected-resource", then the resource's path.
func (p ProtectedResource) MetadataURL() string {
	u, err := url.Parse(p.Resource)
	if err != nil {
		return ""
	}
	return u.Scheme + "://" + u.Host + "/.well-known/oauth-protected-resource" + strings.TrimSuffix(u.EscapedPath(), "/")
}

// MetadataHandler serves the metadata as JSON. It panics if the resource is invalid, so a
// misconfiguration fails at start.
func (p ProtectedResource) MetadataHandler() http.Handler {
	m, err := p.Metadata()
	if err != nil {
		panic(err)
	}
	body, err := json.Marshal(m)
	if err != nil {
		panic(err)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		_, _ = w.Write(body)
	})
}

// Middleware is Verifier.Middleware and RequireScope for the resource: its refusals name the
// metadata (resource_metadata) and the scopes needed, so MCP clients can find Qeet ID.
func (p ProtectedResource) Middleware(v *Verifier, scopes ...string) func(http.Handler) http.Handler {
	metadata := p.MetadataURL()
	scope := strings.Join(scopes, " ")
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token, ok := bearerToken(r.Header.Get("Authorization"))
			if !ok {
				w.Header().Set("WWW-Authenticate", WWWAuthenticate(metadata, scope, "", ""))
				http.Error(w, "missing bearer token", http.StatusUnauthorized)
				return
			}
			claims, err := v.Verify(r.Context(), token)
			switch {
			case errors.Is(err, ErrKeysUnavailable):
				http.Error(w, "token verification unavailable", http.StatusServiceUnavailable)
				return
			case err != nil:
				w.Header().Set("WWW-Authenticate", WWWAuthenticate(metadata, scope, "invalid_token", ""))
				http.Error(w, "invalid token", http.StatusUnauthorized)
				return
			}
			for _, s := range scopes {
				if !claims.HasScope(s) {
					w.Header().Set("WWW-Authenticate", WWWAuthenticate(metadata, scope, "insufficient_scope", ""))
					http.Error(w, "insufficient scope", http.StatusForbidden)
					return
				}
			}
			next.ServeHTTP(w, r.WithContext(ContextWithClaims(r.Context(), claims)))
		})
	}
}

// WWWAuthenticate builds a Bearer challenge (RFC 6750 section 3, RFC 9728 section 5.1):
// error, error_description, scope and resource_metadata, each quoted and escaped; empty ones are left out.
func WWWAuthenticate(resourceMetadataURL, scope, errorCode, errorDescription string) string {
	var params []string
	for _, p := range [][2]string{
		{"error", errorCode}, {"error_description", errorDescription}, {"scope", scope}, {"resource_metadata", resourceMetadataURL},
	} {
		if p[1] != "" {
			params = append(params, p[0]+`="`+strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(p[1])+`"`)
		}
	}
	if len(params) == 0 {
		return "Bearer"
	}
	return "Bearer " + strings.Join(params, ", ")
}
