package qeetid

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

// Token types a workload's own token is exchanged as (RFC 8693).
const (
	TokenTypeJWT     = "urn:ietf:params:oauth:token-type:jwt"
	TokenTypeIDToken = "urn:ietf:params:oauth:token-type:id_token"
)

// The environment variables workload identity reads when it is not given its settings.
const (
	EnvTrustSourceID     = "QEET_ID_TRUST_SOURCE_ID"
	EnvIdentityTokenFile = "QEET_ID_IDENTITY_TOKEN_FILE" // #nosec G101 -- a variable name, not a credential
	EnvIdentityToken     = "QEET_ID_IDENTITY_TOKEN"      // #nosec G101 -- a variable name, not a credential
)

// WorkloadTokenParams are the parameters of OAuthService.ExchangeWorkloadToken.
type WorkloadTokenParams struct {
	// TrustSourceID is the id of the organization's workload trust source that accepts the token.
	TrustSourceID string
	// SubjectToken is the workload's own token, such as a GitHub Actions job's OIDC token.
	SubjectToken string
	// SubjectTokenType is TokenTypeJWT (when empty) or TokenTypeIDToken.
	SubjectTokenType string
	// Scope narrows the issued token to these space-separated scopes, each one the mapped service
	// principal holds. Empty asks for every scope it holds.
	Scope string
}

// ExchangeWorkloadToken swaps a workload's own token for the access token of the service principal
// the trust source's rules map it to (workload identity federation, RFC 8693 token exchange). No
// client authenticates: the workload's token is the credential. A trust source that checks jti
// takes each token once, so get a fresh one for every exchange. Refusals are *OAuthError values:
// invalid_target for an unknown or disabled trust source, invalid_request for a token it doesn't
// accept (the same answer whatever check failed; the organization's audit log has the reason),
// invalid_scope and unauthorized_client for a disabled service principal.
//
// API: POST /v1/oauth/token
func (s *OAuthService) ExchangeWorkloadToken(ctx context.Context, params WorkloadTokenParams, opts ...RequestOption) (*Token, error) {
	if params.TrustSourceID == "" || params.SubjectToken == "" {
		return nil, errors.New("qeetid: ExchangeWorkloadToken: TrustSourceID and SubjectToken are required")
	}
	subjectType := params.SubjectTokenType
	if subjectType == "" {
		subjectType = TokenTypeJWT
	}
	form := url.Values{
		"grant_type":         {grantTypeTokenExchange},
		"subject_token":      {params.SubjectToken},
		"subject_token_type": {subjectType},
		"audience":           {params.TrustSourceID},
	}
	setIf(form, "scope", params.Scope)
	tok, err := call[Token](ctx, s.c, &request{method: http.MethodPost, path: grantPath, form: form, public: true}, opts)
	if err != nil {
		return nil, err
	}
	tok.received = time.Now()
	return tok, nil
}

// IdentityTokenSource supplies a workload's own token, from its platform. It is asked for a fresh
// one at every exchange. Implementations must be safe for concurrent use.
type IdentityTokenSource interface {
	IdentityToken(ctx context.Context) (string, error)
}

// IdentityTokenFunc adapts a function to the IdentityTokenSource interface, for a platform without
// a source here, such as AWS (sts:GetWebIdentityToken through the AWS SDK).
type IdentityTokenFunc func(ctx context.Context) (string, error)

// IdentityToken calls f(ctx).
func (f IdentityTokenFunc) IdentityToken(ctx context.Context) (string, error) { return f(ctx) }

// maxIdentityTokenBytes bounds a workload token read from a file or a metadata service.
const maxIdentityTokenBytes = 64 << 10

// identityHTTPTimeout bounds one request to a platform's token service.
const identityHTTPTimeout = 10 * time.Second

// IdentityTokenFile reads the token from path at every exchange, so a token the platform rotates on
// disk, such as a Kubernetes projected service account token or AKS's AZURE_FEDERATED_TOKEN_FILE,
// is always current.
func IdentityTokenFile(path string) IdentityTokenSource {
	return IdentityTokenFunc(func(context.Context) (string, error) {
		f, err := os.Open(path) // #nosec G304 G703 -- the path the caller configured
		if err != nil {
			return "", fmt.Errorf("qeetid: identity token file: %w", err)
		}
		defer f.Close()
		return readIdentityToken(f, "identity token file")
	})
}

// IdentityTokenEnv reads the token from the environment variable name at every exchange, such as
// the variable a GitLab CI job's id_tokens keyword sets.
func IdentityTokenEnv(name string) IdentityTokenSource {
	return IdentityTokenFunc(func(context.Context) (string, error) {
		tok := strings.TrimSpace(os.Getenv(name))
		if tok == "" {
			return "", fmt.Errorf("qeetid: identity token: %s is not set", name)
		}
		return tok, nil
	})
}

// GitHubActionsIdentityToken asks the GitHub Actions runner for the job's OIDC token for audience.
// The workflow needs "permissions: id-token: write", which sets ACTIONS_ID_TOKEN_REQUEST_URL and
// ACTIONS_ID_TOKEN_REQUEST_TOKEN.
func GitHubActionsIdentityToken(audience string) IdentityTokenSource {
	return &githubActionsSource{audience: audience, hc: &http.Client{Timeout: identityHTTPTimeout}}
}

type githubActionsSource struct {
	audience string
	hc       *http.Client
}

// IdentityToken asks the Actions runtime for a token for the source's audience.
func (g *githubActionsSource) IdentityToken(ctx context.Context) (string, error) {
	requestURL, bearer := os.Getenv("ACTIONS_ID_TOKEN_REQUEST_URL"), os.Getenv("ACTIONS_ID_TOKEN_REQUEST_TOKEN")
	if requestURL == "" || bearer == "" {
		return "", errors.New("qeetid: GitHub Actions identity token: ACTIONS_ID_TOKEN_REQUEST_URL and _TOKEN are not set; give the job permissions: id-token: write")
	}
	sep := "&"
	if !strings.Contains(requestURL, "?") {
		sep = "?"
	}
	if g.audience != "" {
		requestURL += sep + "audience=" + url.QueryEscape(g.audience)
	}
	body, err := identityGet(ctx, g.hc, requestURL, "GitHub Actions identity token", "Authorization", "bearer "+bearer)
	if err != nil {
		return "", err
	}
	var answer struct {
		Value string `json:"value"`
	}
	if err := json.Unmarshal(body, &answer); err != nil || answer.Value == "" {
		return "", errors.New("qeetid: GitHub Actions identity token: the runner's answer holds no token")
	}
	return answer.Value, nil
}

// googleIdentityURL is the metadata server's identity token address.
const googleIdentityURL = "http://metadata.google.internal/computeMetadata/v1/instance/service-accounts/default/identity"

// GoogleIdentityToken asks the Google Cloud metadata server (Compute Engine, GKE, Cloud Run, Cloud
// Functions) for the attached service account's identity token for audience, in its full format.
func GoogleIdentityToken(audience string) IdentityTokenSource {
	return &googleSource{audience: audience, base: googleIdentityURL, hc: &http.Client{Timeout: identityHTTPTimeout}}
}

type googleSource struct {
	audience, base string
	hc             *http.Client
}

// IdentityToken asks the metadata server for a token for the source's audience.
func (g *googleSource) IdentityToken(ctx context.Context) (string, error) {
	q := url.Values{"audience": {g.audience}, "format": {"full"}}
	body, err := identityGet(ctx, g.hc, g.base+"?"+q.Encode(), "Google identity token", "Metadata-Flavor", "Google")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(body)), nil
}

// azureIMDSURL is the Azure Instance Metadata Service's token address.
const azureIMDSURL = "http://169.254.169.254/metadata/identity/oauth2/token"

// AzureManagedIdentityToken asks for the managed identity's Microsoft Entra token for resource (the
// audience app registration, such as api://<app-id>): from IDENTITY_ENDPOINT on App Service,
// Functions and Container Apps, else from the Instance Metadata Service on a VM or scale set.
// clientID picks a user-assigned identity; empty uses the system-assigned one.
func AzureManagedIdentityToken(resource, clientID string) IdentityTokenSource {
	return &azureSource{resource: resource, clientID: clientID, imds: azureIMDSURL, hc: &http.Client{Timeout: identityHTTPTimeout}}
}

type azureSource struct {
	resource, clientID, imds string
	hc                       *http.Client
}

// IdentityToken asks the managed identity endpoint for a token for the resource.
func (a *azureSource) IdentityToken(ctx context.Context) (string, error) {
	q := url.Values{"resource": {a.resource}}
	if a.clientID != "" {
		q.Set("client_id", a.clientID)
	}
	var body []byte
	var err error
	if endpoint, header := os.Getenv("IDENTITY_ENDPOINT"), os.Getenv("IDENTITY_HEADER"); endpoint != "" && header != "" {
		q.Set("api-version", "2019-08-01")
		body, err = identityGet(ctx, a.hc, endpoint+"?"+q.Encode(), "Azure managed identity token", "X-IDENTITY-HEADER", header)
	} else {
		q.Set("api-version", "2018-02-01")
		body, err = identityGet(ctx, a.hc, a.imds+"?"+q.Encode(), "Azure managed identity token", "Metadata", "true")
	}
	if err != nil {
		return "", err
	}
	var answer struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(body, &answer); err != nil || answer.AccessToken == "" {
		return "", errors.New("qeetid: Azure managed identity token: the answer holds no token")
	}
	return answer.AccessToken, nil
}

// identityGet fetches rawURL with one header and returns at most maxIdentityTokenBytes of a 200
// answer's body. Errors name what but never carry the answer, which may hold a token.
func identityGet(ctx context.Context, hc *http.Client, rawURL, what, header, value string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil) // #nosec G704 -- the platform's own token service
	if err != nil {
		return nil, fmt.Errorf("qeetid: %s: %w", what, err)
	}
	req.Header.Set(header, value)
	resp, err := hc.Do(req) // #nosec G107 G704 -- the platform's own token service
	if err != nil {
		return nil, fmt.Errorf("qeetid: %s: %w", what, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("qeetid: %s: status %d", what, resp.StatusCode)
	}
	body, err := readLimited(resp.Body, what)
	if err != nil {
		return nil, err
	}
	return body, nil
}

// readIdentityToken reads a token of at most maxIdentityTokenBytes from r.
func readIdentityToken(r io.Reader, what string) (string, error) {
	body, err := readLimited(r, what)
	if err != nil {
		return "", err
	}
	tok := strings.TrimSpace(string(body))
	if tok == "" {
		return "", fmt.Errorf("qeetid: %s is empty", what)
	}
	return tok, nil
}

// readLimited reads r whole, refusing more than maxIdentityTokenBytes.
func readLimited(r io.Reader, what string) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(r, maxIdentityTokenBytes+1))
	if err != nil {
		return nil, fmt.Errorf("qeetid: %s: %w", what, err)
	}
	if len(body) > maxIdentityTokenBytes {
		return nil, fmt.Errorf("qeetid: %s: more than %d bytes", what, maxIdentityTokenBytes)
	}
	return body, nil
}

// identityFromEnv is the identity token source the environment names: EnvIdentityTokenFile, else
// EnvIdentityToken.
func identityFromEnv() (IdentityTokenSource, error) {
	if path := os.Getenv(EnvIdentityTokenFile); path != "" {
		return IdentityTokenFile(path), nil
	}
	if os.Getenv(EnvIdentityToken) != "" {
		return IdentityTokenEnv(EnvIdentityToken), nil
	}
	return nil, fmt.Errorf("qeetid: workload identity: no identity token source; give one, or set %s or %s", EnvIdentityTokenFile, EnvIdentityToken)
}

// workloadConfig records WithWorkloadIdentity's settings.
type workloadConfig struct {
	trustSourceID string
	identity      IdentityTokenSource
	scopes        []string
}

// WithWorkloadIdentity authenticates every request with a service principal's access token that the
// client gets by exchanging the workload's own token (workload identity federation): identity
// supplies the token, and trustSourceID names the organization's trust source that maps it to the
// principal. An empty trustSourceID reads QEET_ID_TRUST_SOURCE_ID; a nil identity reads the token
// from the file QEET_ID_IDENTITY_TOKEN_FILE names, else from QEET_ID_IDENTITY_TOKEN. scopes, when
// given, narrow the token to them. The client caches the token and exchanges a fresh identity token
// shortly before it expires.
func WithWorkloadIdentity(trustSourceID string, identity IdentityTokenSource, scopes ...string) Option {
	return optionFunc(func(c *clientConfig) {
		cfg, err := workloadSettings(trustSourceID, identity, scopes)
		if err != nil {
			c.errs = append(c.errs, err)
			return
		}
		c.credentials = append(c.credentials, credentialSpec{name: "WithWorkloadIdentity", wi: cfg})
	})
}

// workloadSettings completes the settings from the environment.
func workloadSettings(trustSourceID string, identity IdentityTokenSource, scopes []string) (*workloadConfig, error) {
	if trustSourceID == "" {
		trustSourceID = os.Getenv(EnvTrustSourceID)
	}
	if trustSourceID == "" {
		return nil, fmt.Errorf("qeetid: WithWorkloadIdentity: no trust source; give its id or set %s", EnvTrustSourceID)
	}
	if identity == nil {
		var err error
		if identity, err = identityFromEnv(); err != nil {
			return nil, err
		}
	}
	return &workloadConfig{trustSourceID: trustSourceID, identity: identity, scopes: append([]string(nil), scopes...)}, nil
}

// NewWorkloadTokenSource returns a TokenSource of the service principal's access token that c gets
// by exchanging the workload's own token, as WithWorkloadIdentity does, for a program that needs the
// token itself, such as to call another service that accepts Qeet ID tokens.
func NewWorkloadTokenSource(c *Client, trustSourceID string, identity IdentityTokenSource, scopes ...string) (TokenSource, error) {
	cfg, err := workloadSettings(trustSourceID, identity, scopes)
	if err != nil {
		return nil, err
	}
	return newWorkloadSource(c, cfg), nil
}

// workloadSource obtains and caches the service principal's token from workload token exchanges.
type workloadSource struct {
	c     *Client
	cfg   *workloadConfig
	scope string

	mu     sync.Mutex
	token  string
	expiry time.Time
	margin time.Duration
}

func newWorkloadSource(c *Client, cfg *workloadConfig) *workloadSource {
	return &workloadSource{c: c, cfg: cfg, scope: strings.Join(cfg.scopes, " ")}
}

// Token returns the cached token, exchanging a fresh identity token when there is none or it is
// about to expire: a minute before, or a quarter of its lifetime for a short one. Concurrent callers
// share one exchange.
func (s *workloadSource) Token(ctx context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.token != "" && time.Now().Add(s.margin).Before(s.expiry) {
		return s.token, nil
	}
	subject, err := s.cfg.identity.IdentityToken(ctx)
	if err != nil {
		return "", err
	}
	tok, err := s.c.OAuth.ExchangeWorkloadToken(ctx, WorkloadTokenParams{TrustSourceID: s.cfg.trustSourceID, SubjectToken: subject, Scope: s.scope})
	if err != nil {
		return "", err
	}
	s.token, s.expiry = tok.AccessToken, tok.Expiry()
	s.margin = min(tokenRefreshMargin, time.Until(s.expiry)/4)
	return s.token, nil
}
