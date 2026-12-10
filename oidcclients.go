package qeetid

import (
	"context"
	"net/http"
	"time"
)

// OIDCClientsService manages the applications that sign people in with Qeet ID over OpenID Connect.
type OIDCClientsService struct{ c *Client }

// List lists an organization's applications.
//
// API: GET /v1/organizations/{organizationID}/oidc/clients
func (s *OIDCClientsService) List(ctx context.Context, organizationID string, opts ...RequestOption) (*Page[OIDCClient], error) {
	return call[Page[OIDCClient]](ctx, s.c, &request{
		method:   http.MethodGet,
		path:     "/v1/organizations/{organizationID}/oidc/clients",
		pathArgs: []string{organizationID},
	}, opts)
}

// Create registers an application. The result carries its secret, shown only once.
//
// API: POST /v1/organizations/{organizationID}/oidc/clients
func (s *OIDCClientsService) Create(ctx context.Context, organizationID string, params CreateOIDCClientParams, opts ...RequestOption) (*CreateOIDCClientResult, error) {
	return call[CreateOIDCClientResult](ctx, s.c, &request{
		method:   http.MethodPost,
		path:     "/v1/organizations/{organizationID}/oidc/clients",
		pathArgs: []string{organizationID},
		body:     params,
	}, opts)
}

// Get returns an application.
//
// API: GET /v1/organizations/{organizationID}/oidc/clients/{id}
func (s *OIDCClientsService) Get(ctx context.Context, organizationID, clientID string, opts ...RequestOption) (*OIDCClient, error) {
	return call[OIDCClient](ctx, s.c, &request{
		method:   http.MethodGet,
		path:     "/v1/organizations/{organizationID}/oidc/clients/{clientID}",
		pathArgs: []string{organizationID, clientID},
	}, opts)
}

// Update changes an application. Fields left nil are not changed.
//
// API: PATCH /v1/organizations/{organizationID}/oidc/clients/{id}
func (s *OIDCClientsService) Update(ctx context.Context, organizationID, clientID string, params UpdateOIDCClientParams, opts ...RequestOption) (*OIDCClient, error) {
	return call[OIDCClient](ctx, s.c, &request{
		method:   http.MethodPatch,
		path:     "/v1/organizations/{organizationID}/oidc/clients/{clientID}",
		pathArgs: []string{organizationID, clientID},
		body:     params,
	}, opts)
}

// Delete deletes an application.
//
// API: DELETE /v1/organizations/{organizationID}/oidc/clients/{id}
func (s *OIDCClientsService) Delete(ctx context.Context, organizationID, clientID string, opts ...RequestOption) error {
	return s.c.do(ctx, &request{
		method:   http.MethodDelete,
		path:     "/v1/organizations/{organizationID}/oidc/clients/{clientID}",
		pathArgs: []string{organizationID, clientID},
	}, nil, opts)
}

// RotateSecret replaces an application's secret. The result carries the new secret, shown only once.
//
// API: POST /v1/organizations/{organizationID}/oidc/clients/{id}/rotate-secret
func (s *OIDCClientsService) RotateSecret(ctx context.Context, organizationID, clientID string, opts ...RequestOption) (*RotatedClientSecret, error) {
	return call[RotatedClientSecret](ctx, s.c, &request{
		method:   http.MethodPost,
		path:     "/v1/organizations/{organizationID}/oidc/clients/{clientID}/rotate-secret",
		pathArgs: []string{organizationID, clientID},
	}, opts)
}

// AuthFailures lists recent wrong-secret attempts for an application and whether it is locked out.
//
// API: GET /v1/organizations/{organizationID}/oidc/clients/{id}/auth-failures
func (s *OIDCClientsService) AuthFailures(ctx context.Context, organizationID, clientID string, opts ...RequestOption) (*ClientAuthFailures, error) {
	return call[ClientAuthFailures](ctx, s.c, &request{
		method:   http.MethodGet,
		path:     "/v1/organizations/{organizationID}/oidc/clients/{clientID}/auth-failures",
		pathArgs: []string{organizationID, clientID},
	}, opts)
}

// ListShadowAI lists applications with live grants that look like unmanaged AI agents.
//
// API: GET /v1/organizations/{organizationID}/oidc/clients/shadow-ai
func (s *OIDCClientsService) ListShadowAI(ctx context.Context, organizationID string, opts ...RequestOption) (*Page[ShadowAICandidate], error) {
	return call[Page[ShadowAICandidate]](ctx, s.c, &request{
		method:   http.MethodGet,
		path:     "/v1/organizations/{organizationID}/oidc/clients/shadow-ai",
		pathArgs: []string{organizationID},
	}, opts)
}

// AcknowledgeShadowAI records that an administrator reviewed a shadow-AI candidate.
//
// API: POST /v1/organizations/{organizationID}/oidc/clients/{id}/review
func (s *OIDCClientsService) AcknowledgeShadowAI(ctx context.Context, organizationID, clientID string, opts ...RequestOption) error {
	return s.c.do(ctx, &request{
		method:   http.MethodPost,
		path:     "/v1/organizations/{organizationID}/oidc/clients/{clientID}/review",
		pathArgs: []string{organizationID, clientID},
	}, nil, opts)
}

// Approve lets a self-registered application waiting for approval sign people in. A 409
// oidc.client_not_pending answers one that isn't waiting.
//
// API: POST /v1/organizations/{organizationID}/oidc/clients/{id}/approve
func (s *OIDCClientsService) Approve(ctx context.Context, organizationID, clientID string, opts ...RequestOption) (*OIDCClient, error) {
	return call[OIDCClient](ctx, s.c, &request{
		method:   http.MethodPost,
		path:     "/v1/organizations/{organizationID}/oidc/clients/{clientID}/approve",
		pathArgs: []string{organizationID, clientID},
	}, opts)
}

// SelfRegistrationPolicy returns how the organization takes MCP clients that register themselves.
//
// API: GET /v1/organizations/{organizationID}/oidc/dynamic-registration
func (s *OIDCClientsService) SelfRegistrationPolicy(ctx context.Context, organizationID string, opts ...RequestOption) (*SelfRegistrationPolicy, error) {
	return call[SelfRegistrationPolicy](ctx, s.c, &request{
		method:   http.MethodGet,
		path:     "/v1/organizations/{organizationID}/oidc/dynamic-registration",
		pathArgs: []string{organizationID},
	}, opts)
}

// SetSelfRegistrationPolicy replaces the self-registration policy; what params leave out takes its
// default. A person's token needs a recent step-up.
//
// API: PUT /v1/organizations/{organizationID}/oidc/dynamic-registration
func (s *OIDCClientsService) SetSelfRegistrationPolicy(ctx context.Context, organizationID string, params SetSelfRegistrationPolicyParams, opts ...RequestOption) (*SelfRegistrationPolicy, error) {
	return call[SelfRegistrationPolicy](ctx, s.c, &request{
		method:   http.MethodPut,
		path:     "/v1/organizations/{organizationID}/oidc/dynamic-registration",
		pathArgs: []string{organizationID},
		body:     params,
	}, opts)
}

// SelfRegistrationPolicy is how an organization takes MCP clients that register themselves.
type SelfRegistrationPolicy struct {
	Enabled bool `json:"enabled"`
	// The most a self-registered application may ask for.
	Scopes       []string     `json:"scopes"`
	ApprovalMode ApprovalMode `json:"approval_mode"`
	// Host names whose applications are trusted, each with its subdomains.
	TrustedDomains []string `json:"trusted_domains"`
	// Nil while it is the default.
	UpdatedAt *time.Time `json:"updated_at,omitempty"`
}

// SetSelfRegistrationPolicyParams replaces a self-registration policy.
type SetSelfRegistrationPolicyParams struct {
	Enabled        bool         `json:"enabled"`
	Scopes         []string     `json:"scopes,omitempty"`
	ApprovalMode   ApprovalMode `json:"approval_mode,omitempty"`
	TrustedDomains []string     `json:"trusted_domains,omitempty"`
}

// ApprovalMode is a string enumeration used by SelfRegistrationPolicy.ApprovalMode.
type ApprovalMode string

// Values of ApprovalMode. The server may add values; handle an unknown one gracefully.
const (
	// ApprovalOpen adds every self-registered application approved.
	ApprovalOpen ApprovalMode = "open"
	// ApprovalRequired adds those from a trusted domain approved, and the others waiting for approval.
	ApprovalRequired ApprovalMode = "approval"
	// ApprovalTrustedOnly adds only those from a trusted domain.
	ApprovalTrustedOnly ApprovalMode = "trusted_only"
)

// OIDCClient is an application that signs people in with Qeet ID over OpenID Connect.
type OIDCClient struct {
	ID             string         `json:"id,omitempty"`
	OrganizationID string         `json:"organization_id,omitempty"`
	ClientID       string         `json:"client_id,omitempty"`
	Type           OIDCClientType `json:"type,omitempty"`
	Name           string         `json:"name,omitempty"`
	RedirectURIs   []string       `json:"redirect_uris,omitempty"`
	PostLogoutURIs []string       `json:"post_logout_uris,omitempty"`
	GrantTypes     []string       `json:"grant_types,omitempty"`
	Scopes         []string       `json:"scopes,omitempty"`
	CreatedAt      time.Time      `json:"created_at,omitzero"`
	// When this confidential application's exemption from sending a PKCE code_challenge ends; null for
	// none.
	PKCEExemptUntil *time.Time `json:"pkce_exempt_until,omitempty"`
	// Receives a signed logout token (OpenID Connect Back-Channel Logout, with sid) when someone the
	// application signed in signs out; "" for none.
	BackchannelLogoutURI string `json:"backchannel_logout_uri,omitempty"`
	// Loaded by the hosted signed-out page (with iss and sid) when someone the application signed in
	// signs out; "" for none.
	FrontchannelLogoutURI string `json:"frontchannel_logout_uri,omitempty"`
	// The application's logo, an https URL, shown on the hosted sign-in page; "" for none (set "" to
	// clear).
	LogoURI string `json:"logo_uri,omitempty"`
	// The application's home page, an https URL; the hosted sign-in page shows its host. "" for none (set
	// "" to clear).
	ClientURI string `json:"client_uri,omitempty"`
	// The origins a browser application calls the token, userinfo, revocation and introspection endpoints
	// from, which CORS then allows (without credentials): those the application set, else the origins of
	// its http(s) redirect URIs.
	WebOrigins []string `json:"web_origins,omitempty"`
	// How it came: added by an administrator, or self-registered by an MCP client (unverified).
	Registration OIDCClientRegistration `json:"registration,omitempty"`
	// The client ID a self-registered application presents; "" for an administrator's.
	ExternalClientID string `json:"external_client_id,omitempty"`
	// False for a self-registered application.
	Verified bool `json:"verified"`
	// A self-registered application nobody signs in to until an administrator approves it.
	PendingApproval bool       `json:"pending_approval"`
	ApprovedAt      *time.Time `json:"approved_at,omitempty"`
	ApprovedBy      *string    `json:"approved_by,omitempty"`
	// When someone last started signing in through a self-registered application.
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
}

// OIDCClientRegistration is a string enumeration used by OIDCClient.Registration.
type OIDCClientRegistration string

// Values of OIDCClientRegistration. The server may add values; handle an unknown one gracefully.
const (
	OIDCClientRegistrationAdministrator    OIDCClientRegistration = "administrator"
	OIDCClientRegistrationDynamic          OIDCClientRegistration = "dynamic"
	OIDCClientRegistrationMetadataDocument OIDCClientRegistration = "metadata_document"
)

// OIDCClientType is a string enumeration used by OIDCClient.Type.
type OIDCClientType string

// Values of OIDCClientType. The server may add values; handle an unknown one gracefully.
const (
	OIDCClientTypePublic       OIDCClientType = "public"
	OIDCClientTypeConfidential OIDCClientType = "confidential"
)

// CreateOIDCClientParams is the request body of OIDCClientsService.Create.
type CreateOIDCClientParams struct {
	OrganizationID string         `json:"organization_id,omitempty"`
	Name           string         `json:"name,omitempty"`
	Type           OIDCClientType `json:"type,omitempty"`
	RedirectURIs   []string       `json:"redirect_uris,omitempty"`
	PostLogoutURIs []string       `json:"post_logout_uris,omitempty"`
	// Any of authorization_code, refresh_token, urn:ietf:params:oauth:grant-type:device_code, token
	// exchange (token_exchange or urn:ietf:params:oauth:grant-type:token-exchange; confidential only) and
	// urn:openid:params:grant-type:ciba (confidential only). client_credentials is refused with
	// oidc.grant_type_unsupported: a machine caller is a service principal, which gets its tokens from
	// POST /v1/oauth/token.
	GrantTypes []string `json:"grant_types,omitempty"`
	// The scopes the application may request. offline_access needs no entry: an application registered
	// for refresh_token may always request it. Listing offline_access opts the application in to OpenID
	// Connect Core §11: it then gets a refresh token only for a request granted offline_access, where
	// otherwise every grant to an application registered for refresh_token comes with one.
	Scopes []string `json:"scopes,omitempty"`
	// Receives a signed logout token (OpenID Connect Back-Channel Logout, with sid) when someone the
	// application signed in signs out; "" for none.
	BackchannelLogoutURI string `json:"backchannel_logout_uri,omitempty"`
	// Loaded by the hosted signed-out page (with iss and sid) when someone the application signed in
	// signs out; "" for none.
	FrontchannelLogoutURI string `json:"frontchannel_logout_uri,omitempty"`
	// The application's logo, an https URL, shown on the hosted sign-in page; "" for none (set "" to
	// clear).
	LogoURI string `json:"logo_uri,omitempty"`
	// The application's home page, an https URL; the hosted sign-in page shows its host. "" for none (set
	// "" to clear).
	ClientURI string `json:"client_uri,omitempty"`
	// Origins (scheme, host and optional port: https, or http only for localhost) a browser application
	// calls the OAuth endpoints from. Left out or null: its redirect URIs' origins. An entry that isn't
	// one is refused with 422 oidc.web_origin_invalid.
	WebOrigins []string `json:"web_origins,omitempty"`
}

// CreateOIDCClientResult carries a new application and its client secret, which is shown only once.
type CreateOIDCClientResult struct {
	Client       OIDCClient `json:"client,omitzero"`
	ClientSecret string     `json:"client_secret,omitempty"`
	Warning      string     `json:"warning,omitempty"`
}

// UpdateOIDCClientParams is the request body of OIDCClientsService.Update. Partial (COALESCE-style)
// update; omitted fields are left unchanged.
type UpdateOIDCClientParams struct {
	Name           *string  `json:"name,omitempty"`
	RedirectURIs   []string `json:"redirect_uris,omitempty"`
	PostLogoutURIs []string `json:"post_logout_uris,omitempty"`
	// Any of authorization_code, refresh_token, urn:ietf:params:oauth:grant-type:device_code, token
	// exchange (token_exchange or urn:ietf:params:oauth:grant-type:token-exchange; confidential only) and
	// urn:openid:params:grant-type:ciba (confidential only). client_credentials is refused with
	// oidc.grant_type_unsupported: a machine caller is a service principal, which gets its tokens from
	// POST /v1/oauth/token.
	GrantTypes []string `json:"grant_types,omitempty"`
	// The scopes the application may request. offline_access needs no entry: an application registered
	// for refresh_token may always request it. Listing offline_access opts the application in to OpenID
	// Connect Core §11: it then gets a refresh token only for a request granted offline_access, where
	// otherwise every grant to an application registered for refresh_token comes with one.
	Scopes []string `json:"scopes,omitempty"`
	// Sets (a date-time, within 90 days) or clears (null) a confidential application's PKCE exemption;
	// omitted, unchanged.
	PKCEExemptUntil *time.Time `json:"pkce_exempt_until,omitempty"`
	// Receives a signed logout token (OpenID Connect Back-Channel Logout, with sid) when someone the
	// application signed in signs out; "" for none.
	BackchannelLogoutURI *string `json:"backchannel_logout_uri,omitempty"`
	// Loaded by the hosted signed-out page (with iss and sid) when someone the application signed in
	// signs out; "" for none.
	FrontchannelLogoutURI *string `json:"frontchannel_logout_uri,omitempty"`
	// The application's logo, an https URL, shown on the hosted sign-in page; "" for none (set "" to
	// clear).
	LogoURI *string `json:"logo_uri,omitempty"`
	// The application's home page, an https URL; the hosted sign-in page shows its host. "" for none (set
	// "" to clear).
	ClientURI *string `json:"client_uri,omitempty"`
	// Sets the origins a browser application calls the OAuth endpoints from; null goes back to its
	// redirect URIs' origins; left out, unchanged. An entry that isn't an origin is refused with 422
	// oidc.web_origin_invalid.
	WebOrigins []string `json:"web_origins,omitempty"`
}

// RotatedClientSecret is the result of OIDCClientsService.RotateSecret.
type RotatedClientSecret struct {
	ClientSecret string `json:"client_secret,omitempty"`
	Warning      string `json:"warning,omitempty"`
}

// ClientAuthFailures is the result of OIDCClientsService.AuthFailures.
type ClientAuthFailures struct {
	LockedUntil *time.Time          `json:"locked_until,omitempty"`
	Items       []ClientAuthFailure `json:"items,omitempty"`
}

// ClientAuthFailure is one element of ClientAuthFailures.Items.
type ClientAuthFailure struct {
	At     time.Time `json:"at,omitzero"`
	IP     string    `json:"ip,omitempty"`
	Reason string    `json:"reason,omitempty"`
}

// ShadowAICandidate is one item of the list OIDCClientsService.ListShadowAI returns.
type ShadowAICandidate struct {
	ClientID   string    `json:"client_id,omitempty"`
	CreatedAt  time.Time `json:"created_at,omitzero"`
	GrantTypes []string  `json:"grant_types,omitempty"`
	ID         string    `json:"id,omitempty"`
	LiveGrants int       `json:"live_grants"`
	Name       string    `json:"name,omitempty"`
}
