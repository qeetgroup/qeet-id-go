package qeetid

import (
	"context"
	"net/http"
)

// EmailTemplatesService customizes the emails Qeet ID sends for an organization.
type EmailTemplatesService struct{ c *Client }

// List lists every template with the organization's customization, if any.
//
// API: GET /v1/organizations/{organizationID}/email-templates
func (s *EmailTemplatesService) List(ctx context.Context, organizationID string, opts ...RequestOption) (*EmailTemplates, error) {
	return call[EmailTemplates](ctx, s.c, &request{
		method:   http.MethodGet,
		path:     "/v1/organizations/{organizationID}/email-templates",
		pathArgs: []string{organizationID},
	}, opts)
}

// Get returns a template as the organization sends it: its own version, or the default.
//
// API: GET /v1/organizations/{organizationID}/email-templates/{key}
func (s *EmailTemplatesService) Get(ctx context.Context, organizationID, key string, opts ...RequestOption) (*EmailTemplate, error) {
	return call[EmailTemplate](ctx, s.c, &request{
		method:   http.MethodGet,
		path:     "/v1/organizations/{organizationID}/email-templates/{key}",
		pathArgs: []string{organizationID, key},
	}, opts)
}

// Update saves the organization's version of a template: its words in English, in up to twenty other
// languages, and which language is the default. Qeet ID places the code or the link itself.
//
// API: PUT /v1/organizations/{organizationID}/email-templates/{key}
func (s *EmailTemplatesService) Update(ctx context.Context, organizationID, key string, params UpdateEmailTemplateParams, opts ...RequestOption) (*EmailTemplate, error) {
	return call[EmailTemplate](ctx, s.c, &request{
		method:   http.MethodPut,
		path:     "/v1/organizations/{organizationID}/email-templates/{key}",
		pathArgs: []string{organizationID, key},
		body:     params,
	}, opts)
}

// Reset drops an organization's customization and returns the default template.
//
// API: DELETE /v1/organizations/{organizationID}/email-templates/{key}
func (s *EmailTemplatesService) Reset(ctx context.Context, organizationID, key string, opts ...RequestOption) (*EmailTemplate, error) {
	return call[EmailTemplate](ctx, s.c, &request{
		method:   http.MethodDelete,
		path:     "/v1/organizations/{organizationID}/email-templates/{key}",
		pathArgs: []string{organizationID, key},
	}, opts)
}

// Preview renders a template as it is sent, in the organization's brand, with sample values. Nothing is
// saved or sent. Leave params.Draft nil to preview the saved version.
//
// API: POST /v1/organizations/{organizationID}/email-templates/{key}/preview
func (s *EmailTemplatesService) Preview(ctx context.Context, organizationID, key string, params PreviewEmailTemplateParams, opts ...RequestOption) (*EmailPreview, error) {
	return call[EmailPreview](ctx, s.c, &request{
		method:   http.MethodPost,
		path:     "/v1/organizations/{organizationID}/email-templates/{key}/preview",
		pathArgs: []string{organizationID, key},
		body:     params,
	}, opts)
}

// SendTest sends a template to the calling person's verified email address.
//
// API: POST /v1/organizations/{organizationID}/email-templates/{key}/test
func (s *EmailTemplatesService) SendTest(ctx context.Context, organizationID, key string, params SendTestEmailParams, opts ...RequestOption) (*TestEmailResult, error) {
	return call[TestEmailResult](ctx, s.c, &request{
		method:   http.MethodPost,
		path:     "/v1/organizations/{organizationID}/email-templates/{key}/test",
		pathArgs: []string{organizationID, key},
		body:     params,
	}, opts)
}

// EmailTemplates is the result of EmailTemplatesService.List.
type EmailTemplates struct {
	Items        []EmailTemplate            `json:"items,omitempty"`
	Capabilities EmailTemplatesCapabilities `json:"capabilities,omitzero"`
}

// EmailTemplate is an email Qeet ID sends, with the organization's version if it has one.
type EmailTemplate struct {
	Key         string `json:"key,omitempty"`
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
	// Whether the email carries a code to type or a button.
	Kind EmailTemplateKind `json:"kind,omitempty"`
	// The English words.
	Content EmailLocalizedContent `json:"content,omitzero"`
	// Non-English BCP-47 language variants; English remains the base content.
	Translations  map[string]EmailLocalizedContent `json:"translations,omitempty"`
	DefaultLocale string                           `json:"default_locale,omitempty"`
	// The variables its words may use.
	Variables     []string                   `json:"variables,omitempty"`
	Custom        bool                       `json:"custom"`
	DeliveryScope EmailTemplateDeliveryScope `json:"delivery_scope,omitempty"`
}

// EmailTemplateKind is a string enumeration used by EmailTemplate.Kind.
type EmailTemplateKind string

// Values of EmailTemplateKind. The server may add values; handle an unknown one gracefully.
const (
	// A code to type, such as email verification or a two-step code.
	EmailTemplateKindCode EmailTemplateKind = "code"
	// A button with a link.
	EmailTemplateKindLink EmailTemplateKind = "link"
)

// EmailLocalizedContent is a template's words in one language: the parts an organization writes, each
// on one line, using only the template's variables. Qeet ID adds the rest of the email (the code or the
// link, when it expires, where it was asked from, a line for anyone who didn't ask, and the footer) in
// the organization's brand. Limits count Unicode characters.
type EmailLocalizedContent struct {
	// Required; at most 200 characters.
	Subject string `json:"subject,omitempty"`
	// Shown after the subject in most inboxes; at most 200 characters.
	Preheader string `json:"preheader,omitempty"`
	// Required; at most 120 characters.
	Heading string `json:"heading,omitempty"`
	// Required; at most 600 characters.
	Message string `json:"message,omitempty"`
	// The button's words, at most 40 characters. Required for a link template, and not allowed on a code
	// template.
	ButtonText string `json:"button_text,omitempty"`
}

// EmailTemplateDeliveryScope is a string enumeration used by EmailTemplate.DeliveryScope.
type EmailTemplateDeliveryScope string

// Values of EmailTemplateDeliveryScope. The server may add values; handle an unknown one gracefully.
const (
	EmailTemplateDeliveryScopeOrganization EmailTemplateDeliveryScope = "organization"
	EmailTemplateDeliveryScopePlatform     EmailTemplateDeliveryScope = "platform"
)

// EmailTemplatesCapabilities is the type of EmailTemplates.Capabilities.
type EmailTemplatesCapabilities struct {
	Localization bool `json:"localization"`
	// Whether a mail transport is configured for SendTest.
	TestEmail bool `json:"test_email"`
}

// UpdateEmailTemplateParams is a template as the editor saves it: its words in English, in up to twenty
// other languages, and which language is the default. It is the request body of
// EmailTemplatesService.Update, and the draft of Preview and SendTest.
type UpdateEmailTemplateParams struct {
	// The English words. Required.
	Content EmailLocalizedContent `json:"content"`
	// Non-English BCP-47 language variants, at most 20; English remains the base content.
	Translations map[string]EmailLocalizedContent `json:"translations,omitempty"`
	// The default language; the server reads an absent one as en.
	DefaultLocale string `json:"default_locale,omitempty"`
}

// PreviewEmailTemplateParams is the request body of EmailTemplatesService.Preview.
type PreviewEmailTemplateParams struct {
	// Each value is limited to 4096 UTF-8 bytes.
	Vars   map[string]string          `json:"vars,omitempty"`
	Locale string                     `json:"locale,omitempty"`
	Draft  *UpdateEmailTemplateParams `json:"draft,omitempty"`
}

// EmailPreview is the result of EmailTemplatesService.Preview.
type EmailPreview struct {
	Subject   string `json:"subject,omitempty"`
	Preheader string `json:"preheader,omitempty"`
	// The plain text sent beside the HTML.
	Body   string `json:"body,omitempty"`
	HTML   string `json:"html,omitempty"`
	Locale string `json:"locale,omitempty"`
}

// SendTestEmailParams is the request body of EmailTemplatesService.SendTest.
type SendTestEmailParams struct {
	Draft  UpdateEmailTemplateParams `json:"draft"`
	Locale string                    `json:"locale,omitempty"`
}

// TestEmailResult is the result of EmailTemplatesService.SendTest.
type TestEmailResult struct {
	Status TestEmailStatus `json:"status,omitempty"`
}

// TestEmailStatus is a string enumeration used by TestEmailResult.Status.
type TestEmailStatus string

// Values of TestEmailStatus. The server may add values; handle an unknown one gracefully.
const (
	TestEmailStatusAccepted TestEmailStatus = "accepted"
)
