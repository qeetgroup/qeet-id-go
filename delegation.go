package qeetid

import (
	"context"
	"net/http"
	"time"
)

// OAuthDelegationService manages an organization's ceilings on delegation by token exchange and explains chains.
type OAuthDelegationService struct{ c *Client }

// Actor types a delegation chain and a may_act policy name.
const (
	ActorTypeAgent   = "agent"
	ActorTypeService = "service"
	ActorTypeUser    = "user"
)

// Whom agents may act for under a may_act policy.
const (
	AgentsActForMembers = "members"
	AgentsActForSponsor = "sponsor"
)

// Why a token exchange left a scope out (ScopeRemoval.Reason).
const (
	ScopeReasonClientNotRegistered = "client_not_registered"
	ScopeReasonNotConsented        = "not_consented"
	ScopeReasonActorLacks          = "actor_lacks"
	ScopeReasonOrganizationCeiling = "organization_ceiling"
	ScopeReasonNotRequested        = "not_requested"
)

// MayAct says which actors may act for the organization's people (RFC 8693 section 4.4, as policy).
type MayAct struct {
	// ActorTypes are the kinds of actor allowed: ActorTypeAgent, ActorTypeService, ActorTypeUser.
	ActorTypes []string `json:"actor_types"`
	// Actors, when not nil, are the only agents, service principals or people that may act.
	Actors []string `json:"actors"`
	// AgentsActFor is AgentsActForMembers or AgentsActForSponsor.
	AgentsActFor string `json:"agents_act_for"`
}

// DelegationPolicy is an organization's ceilings on delegation by token exchange.
type DelegationPolicy struct {
	// MaxDepth is how many exchanges deep a token may be, 1 to 5.
	MaxDepth int `json:"max_depth"`
	// Scopes, when not nil, are the only scopes a delegated token may hold.
	Scopes []string `json:"scopes"`
	// MayAct is who may act for the organization's people.
	MayAct MayAct `json:"may_act"`
	// UpdatedAt is when it last changed; nil while the organization keeps the default.
	UpdatedAt *time.Time `json:"updated_at"`
}

// SetDelegationPolicyParams replace a policy: nil Scopes means no list, an empty one allows nothing.
type SetDelegationPolicyParams struct {
	// MaxDepth is 1 to 5.
	MaxDepth int `json:"max_depth"`
	// Scopes limits the scopes a delegated token may hold; nil for no list.
	Scopes []string `json:"scopes"`
	// MayAct, when nil, restores the default: any actor for any member.
	MayAct *MayAct `json:"may_act,omitempty"`
}

// DelegationParty is the person a token is about, or one actor in its chain.
type DelegationParty struct {
	Sub       string `json:"sub"`
	ActorType string `json:"actor_type"`
	AgentID   string `json:"agent_id,omitempty"`
}

// ScopeRemoval is a scope a token exchange left out, and why (a ScopeReason… constant).
type ScopeRemoval struct {
	Scope  string `json:"scope"`
	Reason string `json:"reason"`
}

// DelegationHop is one token exchange in a chain and how the scopes narrowed.
type DelegationHop struct {
	Depth         int              `json:"depth"`
	Grant         string           `json:"grant"`
	TokenID       string           `json:"token_id"`
	ParentTokenID string           `json:"parent_token_id"`
	ClientID      string           `json:"client_id"`
	Actor         *DelegationParty `json:"actor"`
	ScopesHeld    []string         `json:"scopes_held"`
	ScopesGranted []string         `json:"scopes_granted"`
	ScopesRemoved []ScopeRemoval   `json:"scopes_removed"`
	Resource      string           `json:"resource,omitempty"`
	ExchangedAt   time.Time        `json:"exchanged_at"`
	ExpiresAt     time.Time        `json:"expires_at"`
}

// DelegationExplanation traces a token from its person through every actor, as structure, Summary and Trace lines.
type DelegationExplanation struct {
	TokenID  string            `json:"token_id"`
	Subject  DelegationParty   `json:"subject"`
	Chain    []DelegationParty `json:"chain"`
	Scope    []string          `json:"scope"`
	Depth    int               `json:"depth"`
	MaxDepth int               `json:"max_depth"`
	Complete bool              `json:"complete"`
	Hops     []DelegationHop   `json:"hops"`
	Summary  string            `json:"summary"`
	Trace    []string          `json:"trace"`
}

// GetPolicy returns an organization's delegation policy, or the default when it set none.
//
// API: GET /v1/organizations/{organizationID}/oidc/delegation-policy
func (s *OAuthDelegationService) GetPolicy(ctx context.Context, organizationID string, opts ...RequestOption) (*DelegationPolicy, error) {
	return call[DelegationPolicy](ctx, s.c, &request{
		method:   http.MethodGet,
		path:     "/v1/organizations/{organizationID}/oidc/delegation-policy",
		pathArgs: []string{organizationID},
	}, opts)
}

// SetPolicy replaces an organization's delegation policy; it needs a recent step-up and a plan with token exchange.
//
// API: PUT /v1/organizations/{organizationID}/oidc/delegation-policy
func (s *OAuthDelegationService) SetPolicy(ctx context.Context, organizationID string, params SetDelegationPolicyParams, opts ...RequestOption) (*DelegationPolicy, error) {
	return call[DelegationPolicy](ctx, s.c, &request{
		method:   http.MethodPut,
		path:     "/v1/organizations/{organizationID}/oidc/delegation-policy",
		pathArgs: []string{organizationID},
		body:     params,
	}, opts)
}

// Explain traces one of an organization's delegated tokens by its jti (an audit event's token_id).
//
// API: GET /v1/organizations/{organizationID}/oidc/delegations/{tokenID}
func (s *OAuthDelegationService) Explain(ctx context.Context, organizationID, tokenID string, opts ...RequestOption) (*DelegationExplanation, error) {
	return call[DelegationExplanation](ctx, s.c, &request{
		method:   http.MethodGet,
		path:     "/v1/organizations/{organizationID}/oidc/delegations/{tokenID}",
		pathArgs: []string{organizationID, tokenID},
	}, opts)
}
