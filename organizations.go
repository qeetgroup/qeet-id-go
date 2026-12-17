package qeetid

import (
	"context"
	"iter"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// OrganizationsService manages organizations. Every other resource belongs to exactly one organization.
type OrganizationsService struct{ c *Client }

// List lists the organizations the caller can see, one page at a time.
//
// API: GET /v1/organizations
func (s *OrganizationsService) List(ctx context.Context, params *ListOrganizationsParams, opts ...RequestOption) (*Page[Organization], error) {
	return call[Page[Organization]](ctx, s.c, &request{method: http.MethodGet, path: "/v1/organizations", query: params.values()}, opts)
}

// All returns an iterator over every item List returns, across all pages. It fetches a page only when
// the loop needs it, and breaking out of the loop stops paging. A failed request ends the iteration
// with a non-nil error.
func (s *OrganizationsService) All(ctx context.Context, params *ListOrganizationsParams, opts ...RequestOption) iter.Seq2[*Organization, error] {
	return paginate(ctx, params.cursor(), func(ctx context.Context, cursor string) (*Page[Organization], error) {
		return s.List(ctx, params.withCursor(cursor), opts...)
	})
}

// Create creates an organization. The calling person becomes its owner; the result carries the new organization and
// a token pair scoped to it.
//
// API: POST /v1/organizations
func (s *OrganizationsService) Create(ctx context.Context, params CreateOrganizationParams, opts ...RequestOption) (*CreateOrganizationResult, error) {
	return call[CreateOrganizationResult](ctx, s.c, &request{method: http.MethodPost, path: "/v1/organizations", body: params}, opts)
}

// Get returns an organization.
//
// API: GET /v1/organizations/{organizationID}
func (s *OrganizationsService) Get(ctx context.Context, organizationID string, opts ...RequestOption) (*Organization, error) {
	return call[Organization](ctx, s.c, &request{method: http.MethodGet, path: "/v1/organizations/{organizationID}", pathArgs: []string{organizationID}}, opts)
}

// Update changes an organization's name, status, logo or metadata. The plan changes through Billing.
//
// API: PATCH /v1/organizations/{organizationID}
func (s *OrganizationsService) Update(ctx context.Context, organizationID string, params UpdateOrganizationParams, opts ...RequestOption) (*Organization, error) {
	return call[Organization](ctx, s.c, &request{
		method:   http.MethodPatch,
		path:     "/v1/organizations/{organizationID}",
		pathArgs: []string{organizationID},
		body:     params,
	}, opts)
}

// Delete schedules an organization for deletion. The organization is deleted when DeletionDueAt passes unless
// CancelDeletion is called first.
//
// API: DELETE /v1/organizations/{organizationID}
func (s *OrganizationsService) Delete(ctx context.Context, organizationID string, opts ...RequestOption) (*OrganizationDeletion, error) {
	return call[OrganizationDeletion](ctx, s.c, &request{
		method:   http.MethodDelete,
		path:     "/v1/organizations/{organizationID}",
		pathArgs: []string{organizationID},
	}, opts)
}

// CancelDeletion cancels a scheduled organization deletion.
//
// API: POST /v1/organizations/{organizationID}/deletion/cancel
func (s *OrganizationsService) CancelDeletion(ctx context.Context, organizationID string, opts ...RequestOption) (*Organization, error) {
	return call[Organization](ctx, s.c, &request{
		method:   http.MethodPost,
		path:     "/v1/organizations/{organizationID}/deletion/cancel",
		pathArgs: []string{organizationID},
	}, opts)
}

// ListTestOrganizations lists an organization's test organizations, newest first. A test organization is an
// organization of its own for development or staging: its people, applications and settings are its own, it has
// its parent's plan, and it isn't billed. Page.Truncated reports a list cut short by the server's cap.
//
// API: GET /v1/organizations/{organizationID}/test-organizations
func (s *OrganizationsService) ListTestOrganizations(ctx context.Context, organizationID string, opts ...RequestOption) (*Page[Organization], error) {
	return call[Page[Organization]](ctx, s.c, &request{
		method:   http.MethodGet,
		path:     "/v1/organizations/{organizationID}/test-organizations",
		pathArgs: []string{organizationID},
	}, opts)
}

// CreateTestOrganization creates a test organization of an organization, with the caller its owner. It takes a
// person's token (WithTokenSource): an API key or a service is refused with CodeOrganizationTestNeedsPerson. The
// plan caps how many there are (402 CodePlanLimit, Metadata["resource"] "test_organizations"), and a test
// organization can't have its own (409 CodeOrganizationTestNested). Its features and limits are its parent's, its
// billing is refused with CodeOrganizationTestBilledByParent, and it is suspended, reactivated and deleted with its
// parent. The owner enters it by switching organization; another admin joins it first with JoinTestOrganization.
//
// API: POST /v1/organizations/{organizationID}/test-organizations
func (s *OrganizationsService) CreateTestOrganization(ctx context.Context, organizationID string, params CreateTestOrganizationParams, opts ...RequestOption) (*Organization, error) {
	return call[Organization](ctx, s.c, &request{
		method:   http.MethodPost,
		path:     "/v1/organizations/{organizationID}/test-organizations",
		pathArgs: []string{organizationID},
		body:     params,
	}, opts)
}

// GetTestOrganization returns one of an organization's test organizations. Any other ID is ErrNotFound.
//
// API: GET /v1/organizations/{organizationID}/test-organizations/{id}
func (s *OrganizationsService) GetTestOrganization(ctx context.Context, organizationID, testOrganizationID string, opts ...RequestOption) (*Organization, error) {
	return call[Organization](ctx, s.c, &request{
		method:   http.MethodGet,
		path:     "/v1/organizations/{organizationID}/test-organizations/{testOrganizationID}",
		pathArgs: []string{organizationID, testOrganizationID},
	}, opts)
}

// DeleteTestOrganization deletes one of an organization's test organizations at once, with no grace period, and
// ends every session in it. It takes a person's token with a recent step-up (CodeStepUpRequired otherwise). Any
// other ID is ErrNotFound.
//
// API: DELETE /v1/organizations/{organizationID}/test-organizations/{id}
func (s *OrganizationsService) DeleteTestOrganization(ctx context.Context, organizationID, testOrganizationID string, opts ...RequestOption) error {
	return s.c.do(ctx, &request{
		method:   http.MethodDelete,
		path:     "/v1/organizations/{organizationID}/test-organizations/{testOrganizationID}",
		pathArgs: []string{organizationID, testOrganizationID},
	}, nil, opts)
}

// JoinTestOrganization makes the calling person an admin of one of the organization's test organizations, so they
// can switch into it. It takes a person's token (CodeOrganizationTestNeedsPerson otherwise). A member already
// keeps their roles and gets Joined false. Joining takes a seat within the plan's seats (402 CodePlanLimit).
//
// API: POST /v1/organizations/{organizationID}/test-organizations/{id}/join
func (s *OrganizationsService) JoinTestOrganization(ctx context.Context, organizationID, testOrganizationID string, opts ...RequestOption) (*TestOrganizationJoin, error) {
	return call[TestOrganizationJoin](ctx, s.c, &request{
		method:   http.MethodPost,
		path:     "/v1/organizations/{organizationID}/test-organizations/{testOrganizationID}/join",
		pathArgs: []string{organizationID, testOrganizationID},
	}, opts)
}

// ResetTestOrganization empties one of the organization's test organizations, as it was when made, in one
// transaction. Every session in it ends; its people are erased, except anyone who also belongs to another
// organization, who only leaves it; its applications, keys, connections, groups, custom roles, domains and settings
// are deleted. Its ID, name, slug, built-in roles, audit log and the month's active-user count stay, and the caller
// becomes its owner. It takes a person's token with a recent step-up (CodeOrganizationTestNeedsPerson or
// CodeStepUpRequired otherwise).
//
// API: POST /v1/organizations/{organizationID}/test-organizations/{id}/reset
func (s *OrganizationsService) ResetTestOrganization(ctx context.Context, organizationID, testOrganizationID string, opts ...RequestOption) (*TestOrganizationReset, error) {
	return call[TestOrganizationReset](ctx, s.c, &request{
		method:   http.MethodPost,
		path:     "/v1/organizations/{organizationID}/test-organizations/{testOrganizationID}/reset",
		pathArgs: []string{organizationID, testOrganizationID},
	}, opts)
}

// ListOrganizationsParams holds the optional query parameters of OrganizationsService.List. A nil
// *ListOrganizationsParams sends none.
type ListOrganizationsParams struct {
	// Maximum items to return.
	Limit int
	// Opaque pagination cursor from a prior response's next_cursor.
	Cursor string
}

func (p *ListOrganizationsParams) values() url.Values {
	q := url.Values{}
	if p == nil {
		return q
	}
	if p.Limit != 0 {
		q.Set("limit", strconv.FormatInt(int64(p.Limit), 10))
	}
	if p.Cursor != "" {
		q.Set("cursor", p.Cursor)
	}
	return q
}

func (p *ListOrganizationsParams) cursor() string {
	if p == nil {
		return ""
	}
	return p.Cursor
}

func (p *ListOrganizationsParams) withCursor(cursor string) *ListOrganizationsParams {
	var c ListOrganizationsParams
	if p != nil {
		c = *p
	}
	c.Cursor = cursor
	return &c
}

// Organization is an organization on Qeet ID. Every user, group, role and setting belongs to exactly one
// organization.
type Organization struct {
	ID     string             `json:"id,omitempty"`
	Slug   string             `json:"slug,omitempty"`
	Name   string             `json:"name,omitempty"`
	Status OrganizationStatus `json:"status,omitempty"`
	Plan   OrganizationPlan   `json:"plan,omitempty"`
	// The region this service is hosted in, where the organization's data is held. It is the same for
	// every organization of a deployment and isn't a per-organization data-residency choice.
	Region string `json:"region,omitempty"`
	// The organization's logo, a hosted URL or a small inline data URL; empty when none is set.
	LogoURL   string         `json:"logo_url,omitempty"`
	Metadata  map[string]any `json:"metadata,omitempty"`
	CreatedAt time.Time      `json:"created_at,omitzero"`
	UpdatedAt time.Time      `json:"updated_at,omitzero"`
	// When a scheduled deletion takes effect; null when none is.
	DeletionDueAt *time.Time `json:"deletion_due_at,omitempty"`
	// For a test organization, the organization it belongs to, whose plan it has (read it from Entitlements);
	// nil for any other organization. A test organization's own Plan stays free: it isn't billed.
	ParentOrganizationID *string `json:"parent_organization_id,omitempty"`
	// List-only. Distinct members (rbac.user_roles holders) in this org.
	MemberCount int `json:"member_count"`
	// List-only. Members with at least one MFA factor enrolled.
	MFAEnabledCount int `json:"mfa_enabled_count"`
}

// OrganizationStatus is a string enumeration used by Organization.Status.
type OrganizationStatus string

// Values of OrganizationStatus. The server may add values; handle an unknown one gracefully.
const (
	OrganizationStatusActive    OrganizationStatus = "active"
	OrganizationStatusSuspended OrganizationStatus = "suspended"
)

// OrganizationPlan is a string enumeration used by Organization.Plan.
type OrganizationPlan string

// Values of OrganizationPlan. The server may add values; handle an unknown one gracefully.
const (
	OrganizationPlanFree       OrganizationPlan = "free"
	OrganizationPlanStarter    OrganizationPlan = "starter"
	OrganizationPlanPro        OrganizationPlan = "pro"
	OrganizationPlanEnterprise OrganizationPlan = "enterprise"
)

// CreateOrganizationParams is the request body of OrganizationsService.Create.
type CreateOrganizationParams struct {
	Slug string `json:"slug,omitempty"`
	Name string `json:"name,omitempty"`
	// Only the free plan is created here (it may be left out); a paid plan answers 402
	// billing.checkout_required, since it starts with checkout.
	Plan OrganizationPlan `json:"plan,omitempty"`
	// Optional. Only the region this service is hosted in is accepted (422 organization.region_unavailable,
	// with metadata.available, otherwise); the organization is created there either way.
	Region string `json:"region,omitempty"`
	// Optional logo, a hosted URL or a small inline data URL, up to 3,000,000 characters.
	LogoURL  string         `json:"logo_url,omitempty"`
	Metadata map[string]any `json:"metadata,omitempty"`
}

// CreateOrganizationResult is the result of OrganizationsService.Create: the new organization and a token pair for its
// owner, scoped to it.
type CreateOrganizationResult struct {
	Organization   Organization `json:"organization,omitzero"`
	OrganizationID string       `json:"organization_id,omitempty"`
	Roles          []string     `json:"roles,omitempty"`
	AccessToken    string       `json:"access_token,omitempty"`
	TokenType      string       `json:"token_type,omitempty"`
	ExpiresAt      time.Time    `json:"expires_at,omitzero"`
	RefreshToken   string       `json:"refresh_token,omitempty"`
	SessionID      string       `json:"session_id,omitempty"`
	UserID         string       `json:"user_id,omitempty"`
}

// UpdateOrganizationParams is the request body of OrganizationsService.Update.
type UpdateOrganizationParams struct {
	Name   *string             `json:"name,omitempty"`
	Status *OrganizationStatus `json:"status,omitempty"`
	// Read-only: the same value is accepted, as a form sends every field back; another is refused with
	// 422 organization.region_read_only.
	Region *string `json:"region,omitempty"`
	// The logo, a hosted URL or a small inline data URL, up to 3,000,000 characters; empty removes it.
	LogoURL  *string        `json:"logo_url,omitempty"`
	Metadata map[string]any `json:"metadata,omitempty"`
}

// IsTestOrganization reports whether o is a test organization of another organization.
func (o *Organization) IsTestOrganization() bool {
	return o != nil && o.ParentOrganizationID != nil && *o.ParentOrganizationID != ""
}

// CreateTestOrganizationParams is the request body of OrganizationsService.CreateTestOrganization.
type CreateTestOrganizationParams struct {
	// 2 to 64 characters, unique across every organization.
	Slug string `json:"slug,omitempty"`
	// 1 to 200 characters.
	Name string `json:"name,omitempty"`
}

// TestOrganizationJoin is the result of OrganizationsService.JoinTestOrganization.
type TestOrganizationJoin struct {
	Organization Organization `json:"organization,omitzero"`
	// Joined is true when the caller was added now, false when they were already a member.
	Joined bool `json:"joined"`
}

// TestOrganizationReset is the result of OrganizationsService.ResetTestOrganization: the test organization and
// what the reset removed.
type TestOrganizationReset struct {
	Organization Organization                `json:"organization,omitzero"`
	Reset        TestOrganizationResetCounts `json:"reset,omitzero"`
}

// TestOrganizationResetCounts counts what a reset removed.
type TestOrganizationResetCounts struct {
	// RowsDeleted counts the rows deleted, by table, such as "auth.oidc_clients".
	RowsDeleted map[string]int `json:"rows_deleted,omitempty"`
	// AccountsRemoved counts the people erased with their accounts.
	AccountsRemoved int `json:"accounts_removed"`
	// AccountsDetached counts the people who also belong to another organization, who only left it.
	AccountsDetached int `json:"accounts_detached"`
}

// OrganizationDeletion is the result of OrganizationsService.Delete.
type OrganizationDeletion struct {
	OrganizationID string    `json:"organization_id,omitempty"`
	DeletionDueAt  time.Time `json:"deletion_due_at,omitzero"`
}
