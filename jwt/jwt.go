// Package jwt verifies Qeet ID access tokens locally, against the signing keys
// Qeet ID publishes, so a resource server can authenticate requests without a
// call to Qeet ID per request.
//
// Qeet ID signs access tokens with ES256, or ML-DSA-65/87 for an application
// that chose it (see WithPostQuantum), and names the key in the kid header.
// A Verifier fetches the public keys from the JWKS endpoint, caches them,
// fetches them again when a token names a key it has not seen (a key
// rotation), and checks the signature, the expiry, the issuer, the audience
// and, with WithOrganizations, the organization:
//
//	v, err := jwt.NewVerifier(issuer, audience, jwt.WithOrganizations(organizationID))
//	if err != nil {
//		log.Fatal(err)
//	}
//	http.Handle("/api/", v.Middleware(api))
//
//	func api(w http.ResponseWriter, r *http.Request) {
//		claims, _ := jwt.ClaimsFromContext(r.Context())
//		fmt.Fprintln(w, "hello", claims.UserID)
//	}
//
// The issuer is the iss value of Qeet ID's tokens; read it from the discovery
// document (OAuthService.Discover in the root package). The audience is the
// API's own audience, or the resource indicator the token was requested for.
// Every organization's tokens share the issuer, and tokens requested without a
// resource share one audience, so pass WithOrganizations with your
// organization's ID: without it, another organization's token is accepted.
//
// Local verification cannot see a session that ended before its token
// expired. Access tokens are short-lived; where revocation must take effect at
// once, ask OAuthService.Introspect. The session.revoked webhook event reports
// only Qeet ID's own sessions (tokens without a client_id), not an
// application's sign-ins.
package jwt

import (
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"encoding/asn1"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Defaults of a Verifier. Each can be changed with an Option.
const (
	// DefaultJWKSURL is where Qeet ID publishes its public signing keys.
	DefaultJWKSURL = "https://api.id.qeet.in/.well-known/jwks.json"
	// DefaultLeeway is the clock skew allowed when checking exp and nbf.
	DefaultLeeway = 30 * time.Second
	// DefaultKeyCacheTTL is how long fetched keys are used before they are
	// fetched again when the key set sends no Cache-Control max-age.
	DefaultKeyCacheTTL = 5 * time.Minute
	// MinKeyCacheTTL is the shortest keys are cached, even when the key set
	// sends max-age=0 or no-store.
	MinKeyCacheTTL = 30 * time.Second
	// MaxKeyCacheTTL is the longest keys are used after they were last
	// fetched, whatever the key set's max-age, and through an outage of the
	// key endpoint.
	MaxKeyCacheTTL = time.Hour
	// DefaultMinRefreshInterval is the shortest time between two fetches
	// triggered by unknown key IDs, so that tokens naming random keys cannot
	// make the verifier hammer the JWKS endpoint.
	DefaultMinRefreshInterval = 30 * time.Second

	maxTokenBytes = 16 << 10
	discoveryPath = "/.well-known/openid-configuration"
	algES256      = "ES256"
	algMLDSA65    = "ML-DSA-65"
	algMLDSA87    = "ML-DSA-87"
)

// signatureBytes is each accepted algorithm's signature length.
var signatureBytes = map[string]int{algES256: 64, algMLDSA65: 3309, algMLDSA87: 4627}

func isMLDSA(alg string) bool { return alg == algMLDSA65 || alg == algMLDSA87 }

// Errors returned by Verify. Every problem with the token itself matches
// ErrInvalidToken; failing to obtain the signing keys matches
// ErrKeysUnavailable instead, because the token may well be valid.
var (
	// ErrInvalidToken matches every reason a token is refused.
	ErrInvalidToken = errors.New("jwt: invalid token")
	// ErrMalformed reports a token that is not a well-formed JWS compact JWT.
	ErrMalformed = fmt.Errorf("%w: malformed", ErrInvalidToken)
	// ErrUnsupportedAlgorithm reports an alg other than ES256, ML-DSA-65 and
	// ML-DSA-87, including "none" and HMAC algorithms; ML-DSA without
	// WithPostQuantum; an alg other than its key's; or ML-DSA on a Go release
	// without crypto/mldsa (before 1.27).
	ErrUnsupportedAlgorithm = fmt.Errorf("%w: unsupported algorithm", ErrInvalidToken)
	// ErrUnknownKey reports a kid that is missing or not among the published
	// keys, even after fetching them again.
	ErrUnknownKey = fmt.Errorf("%w: unknown signing key", ErrInvalidToken)
	// ErrInvalidSignature reports a signature that does not verify.
	ErrInvalidSignature = fmt.Errorf("%w: signature does not verify", ErrInvalidToken)
	// ErrExpired reports a token past its exp, beyond the leeway.
	ErrExpired = fmt.Errorf("%w: expired", ErrInvalidToken)
	// ErrNotYetValid reports a token before its nbf, beyond the leeway.
	ErrNotYetValid = fmt.Errorf("%w: not yet valid", ErrInvalidToken)
	// ErrIssuerMismatch reports an iss other than the verifier's issuer.
	ErrIssuerMismatch = fmt.Errorf("%w: issuer mismatch", ErrInvalidToken)
	// ErrAudienceMismatch reports an aud that does not include the verifier's
	// audience.
	ErrAudienceMismatch = fmt.Errorf("%w: audience mismatch", ErrInvalidToken)
	// ErrOrganizationMismatch reports an organization_id that is not one of
	// those given with WithOrganizations: a token issued in another
	// organization.
	ErrOrganizationMismatch = fmt.Errorf("%w: organization mismatch", ErrInvalidToken)
	// ErrKeysUnavailable reports that the signing keys could not be fetched.
	ErrKeysUnavailable = errors.New("jwt: signing keys unavailable")
)

// Verifier verifies Qeet ID access tokens. It is safe for concurrent use;
// create one and share it, so that its key cache is shared too.
type Verifier struct {
	issuer        string
	audience      string
	organizations []string // nil: any organization
	leeway        time.Duration
	now           func() time.Time
	postQuantum   bool
	keys          *keySet
}

// Option configures a Verifier.
type Option interface {
	apply(*config)
}

type optionFunc func(*config)

func (f optionFunc) apply(c *config) { f(c) }

type config struct {
	jwksURL       string
	postQuantum   bool
	organizations []string
	hc            *http.Client
	leeway        time.Duration
	now           func() time.Time
	cacheTTL      time.Duration
	minRefresh    time.Duration
}

// WithJWKSURL sets where the verifier fetches the ES256 signing keys (default
// DefaultJWKSURL, or with WithPostQuantum the discovery document's jwks_uri).
// It must use https, or http on a loopback host.
func WithJWKSURL(u string) Option {
	return optionFunc(func(c *config) { c.jwksURL = u })
}

// WithPostQuantum makes the verifier accept the tokens of applications signed
// with ML-DSA-65 or ML-DSA-87 (FIPS 204, RFC 9964) as well as ES256 ones. It
// reads the issuer's discovery document ({issuer}/.well-known/openid-configuration),
// which must name the same issuer, and verifies ML-DSA tokens against the keys
// at its pq_jwks_uri and ES256 ones against its jwks_uri (or WithJWKSURL).
// Where Qeet ID has post-quantum tokens off, the document has no pq_jwks_uri
// and the verifier accepts ES256 tokens alone. The issuer must be an https URL.
// ML-DSA needs Go 1.27 or later.
func WithPostQuantum() Option {
	return optionFunc(func(c *config) { c.postQuantum = true })
}

// WithOrganizations makes the verifier accept only tokens issued in one of
// ids (the organization_id claim): your organization's ID, or the IDs of the
// organizations your API serves. Any other is refused with
// ErrOrganizationMismatch. Every organization's tokens share one issuer, and
// tokens requested without a resource share one audience, so without this
// option another organization's token is accepted. A later WithOrganizations
// replaces an earlier one; with no ID, or an empty one, NewVerifier fails.
func WithOrganizations(ids ...string) Option {
	return optionFunc(func(c *config) { c.organizations = append([]string{}, ids...) })
}

// WithHTTPClient sets the HTTP client used to fetch the signing keys. The
// default has a 10-second timeout.
func WithHTTPClient(hc *http.Client) Option {
	return optionFunc(func(c *config) {
		if hc != nil {
			c.hc = hc
		}
	})
}

// WithLeeway sets the clock skew allowed when checking exp and nbf (default
// DefaultLeeway). A negative value is treated as zero.
func WithLeeway(d time.Duration) Option {
	return optionFunc(func(c *config) { c.leeway = max(d, 0) })
}

// WithClock sets the function the verifier reads the current time from.
func WithClock(now func() time.Time) Option {
	return optionFunc(func(c *config) {
		if now != nil {
			c.now = now
		}
	})
}

// WithKeyCacheTTL sets how long fetched keys are used before they are fetched
// again. By default that is the key set's Cache-Control max-age, or
// DefaultKeyCacheTTL without one; a shorter max-age still wins, and the result
// stays between MinKeyCacheTTL and MaxKeyCacheTTL.
func WithKeyCacheTTL(d time.Duration) Option {
	return optionFunc(func(c *config) {
		if d > 0 {
			c.cacheTTL = min(d, MaxKeyCacheTTL)
		}
	})
}

// WithMinRefreshInterval sets the shortest time between two key fetches
// triggered by unknown key IDs (default DefaultMinRefreshInterval).
func WithMinRefreshInterval(d time.Duration) Option {
	return optionFunc(func(c *config) {
		if d >= 0 {
			c.minRefresh = d
		}
	})
}

// NewVerifier returns a Verifier that accepts tokens whose iss equals issuer
// and whose aud includes audience. Both are required: checking them is what
// stops a token issued for another purpose from being accepted here. Pass
// WithOrganizations too: every organization's tokens share the issuer, so it
// is what stops another organization's token.
// NewVerifier makes no network calls; keys are fetched on first use.
func NewVerifier(issuer, audience string, opts ...Option) (*Verifier, error) {
	if issuer == "" || audience == "" {
		return nil, errors.New("jwt: NewVerifier: the issuer and audience are required")
	}
	cfg := config{
		hc:         &http.Client{Timeout: 10 * time.Second},
		leeway:     DefaultLeeway,
		now:        time.Now,
		minRefresh: DefaultMinRefreshInterval,
	}
	for _, o := range opts {
		if o != nil {
			o.apply(&cfg)
		}
	}
	if cfg.organizations != nil && (len(cfg.organizations) == 0 || slices.Contains(cfg.organizations, "")) {
		return nil, errors.New("jwt: WithOrganizations needs your organization's ID, or several, none of them empty")
	}
	discoveryURL := ""
	if cfg.postQuantum {
		if !secureURL(issuer) {
			return nil, fmt.Errorf("jwt: WithPostQuantum reads the issuer's discovery document, so the issuer %q must be an https URL", issuer)
		}
		discoveryURL = strings.TrimSuffix(issuer, "/") + discoveryPath
	} else if cfg.jwksURL == "" {
		cfg.jwksURL = DefaultJWKSURL
	}
	if cfg.jwksURL != "" && !secureURL(cfg.jwksURL) {
		return nil, fmt.Errorf("jwt: the JWKS URL %q must use https; http is allowed only for a loopback host", cfg.jwksURL)
	}
	return &Verifier{
		issuer:        issuer,
		audience:      audience,
		organizations: cfg.organizations,
		leeway:        cfg.leeway,
		now:           cfg.now,
		postQuantum:   cfg.postQuantum,
		keys: &keySet{
			jwksURL:      cfg.jwksURL,
			discoveryURL: discoveryURL,
			issuer:       issuer,
			hc:           cfg.hc,
			now:          cfg.now,
			ttlLimit:     cfg.cacheTTL,
			minRefresh:   cfg.minRefresh,
		},
	}, nil
}

// Verify checks token and returns its claims. A token with any problem is
// refused with an error matching ErrInvalidToken; failing to fetch the keys
// returns an error matching ErrKeysUnavailable.
func (v *Verifier) Verify(ctx context.Context, token string) (*Claims, error) {
	if len(token) > maxTokenBytes {
		return nil, ErrMalformed
	}
	headerB64, rest, ok1 := strings.Cut(token, ".")
	payloadB64, sigB64, ok2 := strings.Cut(rest, ".")
	if !ok1 || !ok2 || strings.Contains(sigB64, ".") || headerB64 == "" || payloadB64 == "" {
		return nil, ErrMalformed
	}

	var header struct {
		Alg  string          `json:"alg"`
		Kid  string          `json:"kid"`
		Crit json.RawMessage `json:"crit"`
	}
	if err := decodeSegment(headerB64, &header); err != nil {
		return nil, err
	}
	wantSig, ok := signatureBytes[header.Alg]
	if !ok || (isMLDSA(header.Alg) && !v.postQuantum) {
		return nil, ErrUnsupportedAlgorithm
	}
	if len(header.Crit) > 0 {
		return nil, fmt.Errorf("%w: unsupported critical header", ErrMalformed)
	}
	if header.Kid == "" {
		return nil, ErrUnknownKey
	}

	sig, err := base64.RawURLEncoding.DecodeString(sigB64)
	if err != nil || len(sig) != wantSig {
		return nil, ErrInvalidSignature
	}
	key, err := v.keys.get(ctx, header.Kid)
	if err != nil {
		return nil, err
	}
	if key.alg != header.Alg {
		return nil, fmt.Errorf("%w: the token's alg is not its key's", ErrUnsupportedAlgorithm)
	}
	if !key.verify([]byte(headerB64+"."+payloadB64), sig) {
		return nil, ErrInvalidSignature
	}

	claims, err := parseClaims(payloadB64)
	if err != nil {
		return nil, err
	}
	now := v.now()
	switch {
	case claims.ExpiresAt.IsZero() || now.After(claims.ExpiresAt.Add(v.leeway)):
		return nil, ErrExpired
	case !claims.NotBefore.IsZero() && now.Add(v.leeway).Before(claims.NotBefore):
		return nil, ErrNotYetValid
	case claims.Issuer != v.issuer:
		return nil, ErrIssuerMismatch
	case !claims.HasAudience(v.audience):
		return nil, ErrAudienceMismatch
	case v.organizations != nil && !slices.Contains(v.organizations, claims.OrganizationID):
		return nil, ErrOrganizationMismatch
	}
	return claims, nil
}

// verifyES256 checks a raw r||s ES256 signature over input.
func verifyES256(key *ecdsa.PublicKey, input, sig []byte) bool {
	digest := sha256.Sum256(input)
	der, err := asn1.Marshal(struct{ R, S *big.Int }{
		R: new(big.Int).SetBytes(sig[:32]),
		S: new(big.Int).SetBytes(sig[32:]),
	})
	return err == nil && ecdsa.VerifyASN1(key, digest[:], der)
}

func decodeSegment(seg string, v any) error {
	b, err := base64.RawURLEncoding.DecodeString(seg)
	if err != nil {
		return ErrMalformed
	}
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.UseNumber()
	if err := dec.Decode(v); err != nil {
		return ErrMalformed
	}
	return nil
}

// secureURL reports whether raw is an absolute https URL, or http on a
// loopback host.
func secureURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return false
	}
	switch u.Scheme {
	case "https":
		return true
	case "http":
		host := u.Hostname()
		if host == "localhost" || strings.HasSuffix(host, ".localhost") {
			return true
		}
		ip := net.ParseIP(host)
		return ip != nil && ip.IsLoopback()
	}
	return false
}
