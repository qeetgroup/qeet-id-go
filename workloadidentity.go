package qeetid

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
)

// WorkloadIdentityService manages workload identity federation: the issuers of workload tokens
// (GitHub Actions, GitLab CI/CD, Kubernetes, AWS, Google Cloud, Microsoft Entra) an organization
// trusts, and the rules that map their tokens to its service principals. A workload swaps its own
// token for the mapped service principal's with OAuthService.ExchangeWorkloadToken or
// WithWorkloadIdentity. Needs a plan with workload_identity to add trust sources and rules.
type WorkloadIdentityService struct{ c *Client }

// ListPresets lists what Qeet ID knows of each platform's workload tokens: the form of its issuer,
// the trust source defaults, its claims, the condition every rule must have to pin a workload, an
// example rule and how a workload gets its token.
//
// API: GET /v1/organizations/{organizationID}/workload-identity-presets
func (s *WorkloadIdentityService) ListPresets(ctx context.Context, organizationID string, opts ...RequestOption) (*Page[WorkloadIdentityPreset], error) {
	return call[Page[WorkloadIdentityPreset]](ctx, s.c, &request{
		method:   http.MethodGet,
		path:     "/v1/organizations/{organizationID}/workload-identity-presets",
		pathArgs: []string{organizationID},
	}, opts)
}

// ListTrustSources lists an organization's workload trust sources, oldest first.
//
// API: GET /v1/organizations/{organizationID}/workload-trust-sources
func (s *WorkloadIdentityService) ListTrustSources(ctx context.Context, organizationID string, opts ...RequestOption) (*Page[WorkloadTrustSource], error) {
	return call[Page[WorkloadTrustSource]](ctx, s.c, &request{
		method:   http.MethodGet,
		path:     "/v1/organizations/{organizationID}/workload-trust-sources",
		pathArgs: []string{organizationID},
	}, opts)
}

// CreateTrustSource trusts an issuer of workload tokens. Its keys are read now; a trust source maps
// no token until a rule is added.
//
// API: POST /v1/organizations/{organizationID}/workload-trust-sources
func (s *WorkloadIdentityService) CreateTrustSource(ctx context.Context, organizationID string, params CreateWorkloadTrustSourceParams, opts ...RequestOption) (*WorkloadTrustSource, error) {
	return call[WorkloadTrustSource](ctx, s.c, &request{
		method:   http.MethodPost,
		path:     "/v1/organizations/{organizationID}/workload-trust-sources",
		pathArgs: []string{organizationID},
		body:     params,
	}, opts)
}

// GetTrustSource returns one of an organization's workload trust sources.
//
// API: GET /v1/organizations/{organizationID}/workload-trust-sources/{id}
func (s *WorkloadIdentityService) GetTrustSource(ctx context.Context, organizationID, trustSourceID string, opts ...RequestOption) (*WorkloadTrustSource, error) {
	return call[WorkloadTrustSource](ctx, s.c, &request{
		method:   http.MethodGet,
		path:     "/v1/organizations/{organizationID}/workload-trust-sources/{trustSourceID}",
		pathArgs: []string{organizationID, trustSourceID},
	}, opts)
}

// UpdateTrustSource changes what the fields set: its name, audience, keys, lifetime cap, jti check,
// or whether it is disabled. Disabling one stops every exchange under it at once.
//
// API: PATCH /v1/organizations/{organizationID}/workload-trust-sources/{id}
func (s *WorkloadIdentityService) UpdateTrustSource(ctx context.Context, organizationID, trustSourceID string, params UpdateWorkloadTrustSourceParams, opts ...RequestOption) (*WorkloadTrustSource, error) {
	return call[WorkloadTrustSource](ctx, s.c, &request{
		method:   http.MethodPatch,
		path:     "/v1/organizations/{organizationID}/workload-trust-sources/{trustSourceID}",
		pathArgs: []string{organizationID, trustSourceID},
		body:     params,
	}, opts)
}

// DeleteTrustSource removes a workload trust source and its rules.
//
// API: DELETE /v1/organizations/{organizationID}/workload-trust-sources/{id}
func (s *WorkloadIdentityService) DeleteTrustSource(ctx context.Context, organizationID, trustSourceID string, opts ...RequestOption) error {
	return s.c.do(ctx, &request{
		method:   http.MethodDelete,
		path:     "/v1/organizations/{organizationID}/workload-trust-sources/{trustSourceID}",
		pathArgs: []string{organizationID, trustSourceID},
	}, nil, opts)
}

// TestTrustSource checks a workload token against a trust source as an exchange would, without
// issuing anything or using the token's jti, and says why it would be refused.
//
// API: POST /v1/organizations/{organizationID}/workload-trust-sources/{id}/test
func (s *WorkloadIdentityService) TestTrustSource(ctx context.Context, organizationID, trustSourceID string, params TestWorkloadTrustSourceParams, opts ...RequestOption) (*WorkloadTokenCheck, error) {
	return call[WorkloadTokenCheck](ctx, s.c, &request{
		method:   http.MethodPost,
		path:     "/v1/organizations/{organizationID}/workload-trust-sources/{trustSourceID}/test",
		pathArgs: []string{organizationID, trustSourceID},
		body:     params,
	}, opts)
}

// ListRules lists a trust source's rules, oldest first.
//
// API: GET /v1/organizations/{organizationID}/workload-trust-sources/{id}/rules
func (s *WorkloadIdentityService) ListRules(ctx context.Context, organizationID, trustSourceID string, opts ...RequestOption) (*Page[WorkloadTrustRule], error) {
	return call[Page[WorkloadTrustRule]](ctx, s.c, &request{
		method:   http.MethodGet,
		path:     "/v1/organizations/{organizationID}/workload-trust-sources/{trustSourceID}/rules",
		pathArgs: []string{organizationID, trustSourceID},
	}, opts)
}

// CreateRule maps the trust source's tokens whose claims meet every condition to a service
// principal whose scopes the caller holds. One condition must pin the workload as the platform's
// preset says.
//
// API: POST /v1/organizations/{organizationID}/workload-trust-sources/{id}/rules
func (s *WorkloadIdentityService) CreateRule(ctx context.Context, organizationID, trustSourceID string, params CreateWorkloadTrustRuleParams, opts ...RequestOption) (*WorkloadTrustRule, error) {
	return call[WorkloadTrustRule](ctx, s.c, &request{
		method:   http.MethodPost,
		path:     "/v1/organizations/{organizationID}/workload-trust-sources/{trustSourceID}/rules",
		pathArgs: []string{organizationID, trustSourceID},
		body:     params,
	}, opts)
}

// GetRule returns one rule of a trust source.
//
// API: GET /v1/organizations/{organizationID}/workload-trust-sources/{id}/rules/{ruleID}
func (s *WorkloadIdentityService) GetRule(ctx context.Context, organizationID, trustSourceID, ruleID string, opts ...RequestOption) (*WorkloadTrustRule, error) {
	return call[WorkloadTrustRule](ctx, s.c, &request{
		method:   http.MethodGet,
		path:     "/v1/organizations/{organizationID}/workload-trust-sources/{trustSourceID}/rules/{ruleID}",
		pathArgs: []string{organizationID, trustSourceID, ruleID},
	}, opts)
}

// UpdateRule changes what the fields set: its service principal, name, conditions, copied claims,
// or whether it is disabled. The result is checked as a new rule is.
//
// API: PATCH /v1/organizations/{organizationID}/workload-trust-sources/{id}/rules/{ruleID}
func (s *WorkloadIdentityService) UpdateRule(ctx context.Context, organizationID, trustSourceID, ruleID string, params UpdateWorkloadTrustRuleParams, opts ...RequestOption) (*WorkloadTrustRule, error) {
	return call[WorkloadTrustRule](ctx, s.c, &request{
		method:   http.MethodPatch,
		path:     "/v1/organizations/{organizationID}/workload-trust-sources/{trustSourceID}/rules/{ruleID}",
		pathArgs: []string{organizationID, trustSourceID, ruleID},
		body:     params,
	}, opts)
}

// DeleteRule removes a trust source's rule.
//
// API: DELETE /v1/organizations/{organizationID}/workload-trust-sources/{id}/rules/{ruleID}
func (s *WorkloadIdentityService) DeleteRule(ctx context.Context, organizationID, trustSourceID, ruleID string, opts ...RequestOption) error {
	return s.c.do(ctx, &request{
		method:   http.MethodDelete,
		path:     "/v1/organizations/{organizationID}/workload-trust-sources/{trustSourceID}/rules/{ruleID}",
		pathArgs: []string{organizationID, trustSourceID, ruleID},
	}, nil, opts)
}

// WorkloadPlatform is the platform a trust source is set up for; its preset decides the issuer's
// form, the defaults and the pin every rule needs.
type WorkloadPlatform string

// The platforms of workload trust sources.
const (
	WorkloadPlatformGitHubActions WorkloadPlatform = "github_actions"
	WorkloadPlatformGitLab        WorkloadPlatform = "gitlab"
	WorkloadPlatformKubernetes    WorkloadPlatform = "kubernetes"
	WorkloadPlatformAWS           WorkloadPlatform = "aws"
	WorkloadPlatformGCP           WorkloadPlatform = "gcp"
	WorkloadPlatformAzure         WorkloadPlatform = "azure"
	WorkloadPlatformCustom        WorkloadPlatform = "custom"
)

// WorkloadJWKSSource is where a trust source's signing keys come from.
type WorkloadJWKSSource string

// The sources of a trust source's keys.
const (
	// WorkloadJWKSDiscovery reads the issuer's discovery document, or one at DiscoveryURL.
	WorkloadJWKSDiscovery WorkloadJWKSSource = "discovery"
	// WorkloadJWKSURL reads the JWKS document at JWKSURL.
	WorkloadJWKSURL WorkloadJWKSSource = "url"
	// WorkloadJWKSInline uses the keys pasted into JWKS, for an issuer Qeet ID can't reach.
	WorkloadJWKSInline WorkloadJWKSSource = "inline"
)

// WorkloadTrustSource is an issuer of workload tokens an organization accepts: tokens it signs for
// Audience, verified against keys from JWKSSource.
type WorkloadTrustSource struct {
	ID             string             `json:"id,omitempty"`
	OrganizationID string             `json:"organization_id,omitempty"`
	Name           string             `json:"name,omitempty"`
	Platform       WorkloadPlatform   `json:"platform,omitempty"`
	Issuer         string             `json:"issuer,omitempty"`
	Audience       string             `json:"audience,omitempty"`
	JWKSSource     WorkloadJWKSSource `json:"jwks_source,omitempty"`
	DiscoveryURL   *string            `json:"discovery_url,omitempty"`
	JWKSURL        *string            `json:"jwks_url,omitempty"`
	// The keys, as a JWKS document (inline only).
	JWKS json.RawMessage `json:"jwks,omitempty"`
	// The longest a workload token may last (exp − iat).
	MaxTokenLifetimeSeconds int `json:"max_token_lifetime_seconds,omitempty"`
	// Each workload token carrying a jti is exchanged once.
	CheckJTI   bool       `json:"check_jti"`
	Disabled   bool       `json:"disabled"`
	CreatedAt  time.Time  `json:"created_at,omitzero"`
	UpdatedAt  time.Time  `json:"updated_at,omitzero"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
}

// CreateWorkloadTrustSourceParams is the request body of WorkloadIdentityService.CreateTrustSource.
// Platform defaults to custom, JWKSSource to discovery, and the lifetime cap and jti check to the
// platform's preset.
type CreateWorkloadTrustSourceParams struct {
	Name                    string             `json:"name,omitempty"`
	Platform                WorkloadPlatform   `json:"platform,omitempty"`
	Issuer                  string             `json:"issuer,omitempty"`
	Audience                string             `json:"audience,omitempty"`
	JWKSSource              WorkloadJWKSSource `json:"jwks_source,omitempty"`
	DiscoveryURL            string             `json:"discovery_url,omitempty"`
	JWKSURL                 string             `json:"jwks_url,omitempty"`
	JWKS                    json.RawMessage    `json:"jwks,omitempty"`
	MaxTokenLifetimeSeconds *int               `json:"max_token_lifetime_seconds,omitempty"`
	CheckJTI                *bool              `json:"check_jti,omitempty"`
}

// UpdateWorkloadTrustSourceParams is the request body of WorkloadIdentityService.UpdateTrustSource:
// each field set replaces the trust source's.
type UpdateWorkloadTrustSourceParams struct {
	Name                    *string             `json:"name,omitempty"`
	Audience                *string             `json:"audience,omitempty"`
	JWKSSource              *WorkloadJWKSSource `json:"jwks_source,omitempty"`
	DiscoveryURL            *string             `json:"discovery_url,omitempty"`
	JWKSURL                 *string             `json:"jwks_url,omitempty"`
	JWKS                    json.RawMessage     `json:"jwks,omitempty"`
	MaxTokenLifetimeSeconds *int                `json:"max_token_lifetime_seconds,omitempty"`
	CheckJTI                *bool               `json:"check_jti,omitempty"`
	Disabled                *bool               `json:"disabled,omitempty"`
}

// TestWorkloadTrustSourceParams is the request body of WorkloadIdentityService.TestTrustSource.
type TestWorkloadTrustSourceParams struct {
	// Token is the workload token to check. It is not kept.
	Token string `json:"token,omitempty"`
}

// WorkloadTokenCheck is what a trust source makes of a workload token.
type WorkloadTokenCheck struct {
	// Accepted reports whether an exchange would be accepted now.
	Accepted bool `json:"accepted"`
	// Reason says why not, such as token_audience or no_rule_matched.
	Reason string `json:"reason,omitempty"`
	// Claims are the token's claims, once its signature, issuer and audience check out.
	Claims             map[string]any      `json:"claims,omitempty"`
	Rules              []WorkloadRuleCheck `json:"rules,omitempty"`
	RuleID             string              `json:"rule_id,omitempty"`
	ServicePrincipalID string              `json:"service_principal_id,omitempty"`
}

// WorkloadRuleCheck is how one rule judged a token's claims.
type WorkloadRuleCheck struct {
	RuleID   string `json:"rule_id,omitempty"`
	Name     string `json:"name,omitempty"`
	Disabled bool   `json:"disabled"`
	Matched  bool   `json:"matched"`
	// FailedConditions are the places (from 0) of the conditions that didn't hold.
	FailedConditions []int `json:"failed_conditions,omitempty"`
}

// WorkloadMatch is how a condition compares a claim with its value.
type WorkloadMatch string

// How conditions match.
const (
	// WorkloadMatchExact needs the claim to be the value, byte for byte.
	WorkloadMatchExact WorkloadMatch = "exact"
	// WorkloadMatchGlob lets * stand for any run of characters and ? for one.
	WorkloadMatchGlob WorkloadMatch = "glob"
)

// WorkloadCondition is one test of a workload token's claim: a top-level claim name, or a JSON
// Pointer such as /kubernetes.io/namespace. A list claim holds when any element does.
type WorkloadCondition struct {
	Claim string        `json:"claim,omitempty"`
	Match WorkloadMatch `json:"match,omitempty"`
	Value string        `json:"value,omitempty"`
}

// WorkloadTrustRule maps a trust source's tokens whose claims meet every condition to a service
// principal, copying CopyClaims into the token it is issued.
type WorkloadTrustRule struct {
	ID                 string              `json:"id,omitempty"`
	OrganizationID     string              `json:"organization_id,omitempty"`
	TrustSourceID      string              `json:"trust_source_id,omitempty"`
	ServicePrincipalID string              `json:"service_principal_id,omitempty"`
	Name               string              `json:"name,omitempty"`
	Conditions         []WorkloadCondition `json:"conditions,omitempty"`
	CopyClaims         []string            `json:"copy_claims,omitempty"`
	Disabled           bool                `json:"disabled"`
	CreatedAt          time.Time           `json:"created_at,omitzero"`
	UpdatedAt          time.Time           `json:"updated_at,omitzero"`
	LastUsedAt         *time.Time          `json:"last_used_at,omitempty"`
}

// CreateWorkloadTrustRuleParams is the request body of WorkloadIdentityService.CreateRule.
type CreateWorkloadTrustRuleParams struct {
	ServicePrincipalID string              `json:"service_principal_id,omitempty"`
	Name               string              `json:"name,omitempty"`
	Conditions         []WorkloadCondition `json:"conditions,omitempty"`
	CopyClaims         []string            `json:"copy_claims,omitempty"`
}

// UpdateWorkloadTrustRuleParams is the request body of WorkloadIdentityService.UpdateRule: each
// field set replaces the rule's.
type UpdateWorkloadTrustRuleParams struct {
	ServicePrincipalID *string              `json:"service_principal_id,omitempty"`
	Name               *string              `json:"name,omitempty"`
	Conditions         *[]WorkloadCondition `json:"conditions,omitempty"`
	CopyClaims         *[]string            `json:"copy_claims,omitempty"`
	Disabled           *bool                `json:"disabled,omitempty"`
}

// WorkloadIdentityPreset is what Qeet ID knows of one platform's workload tokens.
type WorkloadIdentityPreset struct {
	Platform                WorkloadPlatform              `json:"platform,omitempty"`
	Name                    string                        `json:"name,omitempty"`
	Issuer                  string                        `json:"issuer,omitempty"`
	IssuerExample           string                        `json:"issuer_example,omitempty"`
	AudienceHint            string                        `json:"audience_hint,omitempty"`
	JWKSSource              WorkloadJWKSSource            `json:"jwks_source,omitempty"`
	MaxTokenLifetimeSeconds int                           `json:"max_token_lifetime_seconds,omitempty"`
	CheckJTI                bool                          `json:"check_jti"`
	SubjectFormats          []string                      `json:"subject_formats,omitempty"`
	Claims                  []WorkloadPresetClaim         `json:"claims,omitempty"`
	Pin                     string                        `json:"pin,omitempty"`
	ExampleRule             CreateWorkloadTrustRuleParams `json:"example_rule,omitzero"`
	TokenRequest            string                        `json:"token_request,omitempty"`
}

// WorkloadPresetClaim is a claim a platform's tokens carry.
type WorkloadPresetClaim struct {
	Claim       string `json:"claim,omitempty"`
	Description string `json:"description,omitempty"`
	Example     string `json:"example,omitempty"`
}
