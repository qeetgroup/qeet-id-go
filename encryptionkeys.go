package qeetid

import (
	"context"
	"net/http"
	"time"
)

// EncryptionKeysService reports what protects an organization's stored secrets.
type EncryptionKeysService struct{ c *Client }

// Get returns what protects the organization's stored secrets: the data key's strength, where it is
// kept, when it last changed, and how long a deleted organization's data stays in the backups. The
// data key is the same for every organization; each organization and each kind of secret gets its own
// key derived from it. 404 while key management is off. Requires policy.read.
//
// API: GET /v1/organizations/{organizationID}/encryption-keys
func (s *EncryptionKeysService) Get(ctx context.Context, organizationID string, opts ...RequestOption) (*EncryptionKeys, error) {
	return call[EncryptionKeys](ctx, s.c, &request{
		method:   http.MethodGet,
		path:     "/v1/organizations/{organizationID}/encryption-keys",
		pathArgs: []string{organizationID},
	}, opts)
}

// EncryptionKeys describes what protects an organization's stored secrets.
type EncryptionKeys struct {
	// How stored secrets are sealed, such as AES-256-GCM.
	Algorithm string `json:"algorithm,omitempty"`
	// The data key's size: 128, 192 or 256.
	StrengthBits int `json:"strength_bits"`
	// Where the data key is kept.
	Custody EncryptionKeyCustody `json:"custody,omitempty"`
	// When the data key last changed; nil when it hasn't since records began.
	LastRotatedAt *time.Time `json:"last_rotated_at,omitempty"`
	// How often the data key changes, in days; also at once on suspicion.
	RotationDays int `json:"rotation_days"`
	// How long database backups are kept, so how long a deleted organization's data stays in them
	// after it is purged.
	BackupsKeptDays int `json:"backups_kept_days"`
	// How long a deleted organization waits, and can be restored, before its data is purged.
	PurgeAfterDays int `json:"purge_after_days"`
}

// EncryptionKeyCustody is a string enumeration used by EncryptionKeys.Custody.
// Where the data key is kept.
type EncryptionKeyCustody string

// Values of EncryptionKeyCustody. The server may add values; handle an unknown one gracefully.
const (
	// Wrapped by a master key in AWS KMS certified hardware and unwrapped only in the server's memory.
	EncryptionKeyCustodyAWSKMS EncryptionKeyCustody = "aws_kms"
	// A setting given to the server.
	EncryptionKeyCustodyServerSetting EncryptionKeyCustody = "server_setting"
)
