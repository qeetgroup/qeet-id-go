package qeetid

import (
	"context"
	"iter"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// EmailDeliveryService reports on the emails sent for an organization and manages suppressed addresses.
type EmailDeliveryService struct{ c *Client }

// ListMessages lists the emails sent to an address, newest first, one page at a time, and whether it is
// suppressed.
//
// API: GET /v1/organizations/{organizationID}/email/messages
func (s *EmailDeliveryService) ListMessages(ctx context.Context, organizationID string, params *ListEmailMessagesParams, opts ...RequestOption) (*EmailMessages, error) {
	return call[EmailMessages](ctx, s.c, &request{
		method:   http.MethodGet,
		path:     "/v1/organizations/{organizationID}/email/messages",
		pathArgs: []string{organizationID},
		query:    params.values(),
	}, opts)
}

// ListSuppressions lists addresses that bounced or reported spam, newest first, one page at a time.
//
// API: GET /v1/organizations/{organizationID}/email/suppressions
func (s *EmailDeliveryService) ListSuppressions(ctx context.Context, organizationID string, params *ListEmailSuppressionsParams, opts ...RequestOption) (*Page[EmailSuppression], error) {
	return call[Page[EmailSuppression]](ctx, s.c, &request{
		method:   http.MethodGet,
		path:     "/v1/organizations/{organizationID}/email/suppressions",
		pathArgs: []string{organizationID},
		query:    params.values(),
	}, opts)
}

// AllSuppressions returns an iterator over every suppression ListSuppressions returns, across all pages.
// It fetches a page only when the loop needs it, and breaking out of the loop stops paging. A failed
// request ends the iteration with a non-nil error.
func (s *EmailDeliveryService) AllSuppressions(ctx context.Context, organizationID string, params *ListEmailSuppressionsParams, opts ...RequestOption) iter.Seq2[*EmailSuppression, error] {
	return paginate(ctx, params.cursor(), func(ctx context.Context, cursor string) (*Page[EmailSuppression], error) {
		return s.ListSuppressions(ctx, organizationID, params.withCursor(cursor), opts...)
	})
}

// DeleteSuppression clears a suppression so email is sent to the address again.
//
// API: DELETE /v1/organizations/{organizationID}/email/suppressions/{id}
func (s *EmailDeliveryService) DeleteSuppression(ctx context.Context, organizationID, suppressionID string, opts ...RequestOption) error {
	return s.c.do(ctx, &request{
		method:   http.MethodDelete,
		path:     "/v1/organizations/{organizationID}/email/suppressions/{suppressionID}",
		pathArgs: []string{organizationID, suppressionID},
	}, nil, opts)
}

// GetSendingDomain returns the organization's sending domain, its DNS records and their last check.
//
// API: GET /v1/organizations/{organizationID}/email/sending-domain
func (s *EmailDeliveryService) GetSendingDomain(ctx context.Context, organizationID string, opts ...RequestOption) (*EmailSendingDomain, error) {
	return call[EmailSendingDomain](ctx, s.c, &request{
		method:   http.MethodGet,
		path:     "/v1/organizations/{organizationID}/email/sending-domain",
		pathArgs: []string{organizationID},
	}, opts)
}

// VerifySendingDomain looks every record of the sending domain up now and asks the email provider.
//
// API: POST /v1/organizations/{organizationID}/email/sending-domain/verify
func (s *EmailDeliveryService) VerifySendingDomain(ctx context.Context, organizationID string, opts ...RequestOption) (*EmailSendingDomain, error) {
	return call[EmailSendingDomain](ctx, s.c, &request{
		method:   http.MethodPost,
		path:     "/v1/organizations/{organizationID}/email/sending-domain/verify",
		pathArgs: []string{organizationID},
	}, opts)
}

// ListEmailMessagesParams holds the optional query parameters of EmailDeliveryService.ListMessages. A
// nil *ListEmailMessagesParams sends none.
type ListEmailMessagesParams struct {
	To    string
	Limit int
	// The previous page's next_cursor.
	Cursor string
}

func (p *ListEmailMessagesParams) values() url.Values {
	q := url.Values{}
	if p == nil {
		return q
	}
	if p.To != "" {
		q.Set("to", p.To)
	}
	if p.Limit != 0 {
		q.Set("limit", strconv.FormatInt(int64(p.Limit), 10))
	}
	if p.Cursor != "" {
		q.Set("cursor", p.Cursor)
	}
	return q
}

// EmailMessages is the result of EmailDeliveryService.ListMessages.
type EmailMessages struct {
	Items []EmailMessage `json:"items,omitempty"`
	// Present when there is a next page: send it back as Cursor.
	NextCursor  string                    `json:"next_cursor,omitempty"`
	Suppression *EmailMessagesSuppression `json:"suppression,omitempty"`
}

// EmailMessage is an email sent for an organization.
type EmailMessage struct {
	ID string `json:"id,omitempty"`
	// The template the message was sent from (invite
	Template string             `json:"template,omitempty"`
	Status   EmailMessageStatus `json:"status,omitempty"`
	// The provider's reason for a bounce, complaint or failure (for example Permanent/General: 550 no
	// such user).
	Reason    string    `json:"reason,omitempty"`
	SentAt    time.Time `json:"sent_at,omitzero"`
	UpdatedAt time.Time `json:"updated_at,omitzero"`
}

// EmailMessageStatus is a string enumeration used by EmailMessage.Status.
type EmailMessageStatus string

// Values of EmailMessageStatus. The server may add values; handle an unknown one gracefully.
const (
	EmailMessageStatusSent       EmailMessageStatus = "sent"
	EmailMessageStatusDelivered  EmailMessageStatus = "delivered"
	EmailMessageStatusBounced    EmailMessageStatus = "bounced"
	EmailMessageStatusComplained EmailMessageStatus = "complained"
	EmailMessageStatusSuppressed EmailMessageStatus = "suppressed"
	EmailMessageStatusFailed     EmailMessageStatus = "failed"
)

// EmailMessagesSuppression is the type of EmailMessages.Suppression.
type EmailMessagesSuppression struct {
	// This organization's mail caused the suppression; the other fields are present only then.
	Own       bool                   `json:"own"`
	ID        string                 `json:"id,omitempty"`
	Reason    EmailSuppressionReason `json:"reason,omitempty"`
	Detail    string                 `json:"detail,omitempty"`
	CreatedAt time.Time              `json:"created_at,omitzero"`
}

// EmailSuppressionReason is a string enumeration used by EmailMessagesSuppression.Reason.
type EmailSuppressionReason string

// Values of EmailSuppressionReason. The server may add values; handle an unknown one gracefully.
const (
	EmailSuppressionReasonBounce    EmailSuppressionReason = "bounce"
	EmailSuppressionReasonComplaint EmailSuppressionReason = "complaint"
)

// ListEmailSuppressionsParams holds the optional query parameters of
// EmailDeliveryService.ListSuppressions. A nil *ListEmailSuppressionsParams sends none.
type ListEmailSuppressionsParams struct {
	Limit int
	// The previous page's next_cursor.
	Cursor string
}

func (p *ListEmailSuppressionsParams) values() url.Values {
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

func (p *ListEmailSuppressionsParams) cursor() string {
	if p == nil {
		return ""
	}
	return p.Cursor
}

func (p *ListEmailSuppressionsParams) withCursor(cursor string) *ListEmailSuppressionsParams {
	var c ListEmailSuppressionsParams
	if p != nil {
		c = *p
	}
	c.Cursor = cursor
	return &c
}

// EmailSuppression is an address email is not sent to, because it bounced or reported spam.
type EmailSuppression struct {
	ID string `json:"id,omitempty"`
	// The address masked (first character and domain).
	Address   string                 `json:"address,omitempty"`
	Reason    EmailSuppressionReason `json:"reason,omitempty"`
	Detail    string                 `json:"detail,omitempty"`
	CreatedAt time.Time              `json:"created_at,omitzero"`
}

// EmailSendingDomain is the domain the organization's email is sent from once verified.
type EmailSendingDomain struct {
	Domain         string                       `json:"domain"`
	LocalPart      string                       `json:"local_part"`
	FromName       string                       `json:"from_name"`
	FromAddress    string                       `json:"from_address"`
	ReplyTo        string                       `json:"reply_to"`
	Provider       EmailSendingProvider         `json:"provider"`
	Status         EmailSendingDomainStatus     `json:"status"`
	MailFromDomain string                       `json:"mail_from_domain,omitempty"`
	DNSRecords     []EmailSendingDomainRecord   `json:"dns_records"`
	Reputation     EmailSendingDomainReputation `json:"reputation"`
	VerifiedAt     time.Time                    `json:"verified_at,omitzero"`
	LastCheckedAt  time.Time                    `json:"last_checked_at,omitzero"`
	LastError      string                       `json:"last_error,omitempty"`
	// Set while a required record of a verified domain is missing; it fails at FailsAt.
	DNSBrokenSince time.Time `json:"dns_broken_since,omitzero"`
	FailsAt        time.Time `json:"fails_at,omitzero"`
	CreatedAt      time.Time `json:"created_at,omitzero"`
	UpdatedAt      time.Time `json:"updated_at,omitzero"`
}

// EmailSendingProvider is a string enumeration used by EmailSendingDomain.Provider.
type EmailSendingProvider string

// Values of EmailSendingProvider. The server may add values; handle an unknown one gracefully.
const (
	EmailSendingProviderSES EmailSendingProvider = "ses"
	EmailSendingProviderDNS EmailSendingProvider = "dns"
)

// EmailSendingDomainStatus is a string enumeration used by EmailSendingDomain.Status.
type EmailSendingDomainStatus string

// Values of EmailSendingDomainStatus. Email goes from the domain only while it is verified.
const (
	EmailSendingDomainStatusPending  EmailSendingDomainStatus = "pending"
	EmailSendingDomainStatusVerified EmailSendingDomainStatus = "verified"
	EmailSendingDomainStatusFailed   EmailSendingDomainStatus = "failed"
)

// EmailSendingDomainRecord is a DNS record to publish, with what the last check found.
type EmailSendingDomainRecord struct {
	// ownership, dkim, mail_from, spf or dmarc; only required records decide the status.
	Purpose  string                         `json:"purpose"`
	Type     string                         `json:"type"`
	Name     string                         `json:"name"`
	Value    string                         `json:"value"`
	Required bool                           `json:"required"`
	Status   EmailSendingDomainRecordStatus `json:"status"`
}

// EmailSendingDomainRecordStatus is a string enumeration used by EmailSendingDomainRecord.Status.
type EmailSendingDomainRecordStatus string

// Values of EmailSendingDomainRecordStatus. The server may add values; handle an unknown one gracefully.
const (
	EmailSendingDomainRecordFound     EmailSendingDomainRecordStatus = "found"
	EmailSendingDomainRecordMissing   EmailSendingDomainRecordStatus = "missing"
	EmailSendingDomainRecordMismatch  EmailSendingDomainRecordStatus = "mismatch"
	EmailSendingDomainRecordUnchecked EmailSendingDomainRecordStatus = "unchecked"
)

// EmailSendingDomainReputation is how the organization's email fared over the last 30 days.
type EmailSendingDomainReputation struct {
	WindowDays    int     `json:"window_days"`
	Sent          int     `json:"sent"`
	Bounced       int     `json:"bounced"`
	Complained    int     `json:"complained"`
	BounceRate    float64 `json:"bounce_rate"`
	ComplaintRate float64 `json:"complaint_rate"`
	// Above the email provider's review thresholds, with 200 emails or more.
	Warning bool `json:"warning"`
}
