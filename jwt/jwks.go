package jwt

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/qeetgroup/qeet-id-go/internal/version"
)

const maxJWKSBytes = 1 << 20

// keySet caches the published signing keys: the EC keys of the JWKS and,
// with post-quantum, the ML-DSA keys of the discovery document's pq_jwks_uri.
type keySet struct {
	jwksURL      string // the EC key set; "" takes the discovery document's jwks_uri
	discoveryURL string // the issuer's discovery document; "" without post-quantum
	issuer       string
	hc           *http.Client
	now          func() time.Time
	ttlLimit     time.Duration // WithKeyCacheTTL; 0 leaves it to the key sets
	minRefresh   time.Duration

	mu          sync.Mutex
	classic     publishedKeys // EC keys, from jwks_uri
	pq          publishedKeys // ML-DSA keys, from pq_jwks_uri
	fetchedAt   time.Time     // the last refresh that read every key set
	freshFor    time.Duration // the shorter of the key sets' TTLs at fetchedAt
	lastAttempt time.Time
	inFlight    bool   // a fetch is running; callers wait for it
	generation  uint64 // completed fetches, successful or not
	lastErr     error  // the last fetch's error, nil on success

	fetchMu sync.Mutex // one fetch at a time; waiters reuse its result
}

// publishedKeys is one key set as last fetched.
type publishedKeys struct {
	keys        map[string]*verificationKey
	unsupported map[string]string // kid -> ML-DSA alg this Go release can't verify
	ttl         time.Duration
	fetchedAt   time.Time
}

// usable reports whether the set was fetched within MaxKeyCacheTTL.
func (p *publishedKeys) usable(now time.Time) bool {
	return !p.fetchedAt.IsZero() && now.Sub(p.fetchedAt) < MaxKeyCacheTTL
}

// get returns the key named kid. It fetches the key sets when there are none,
// when the cached ones are older than the TTL, or when kid is unknown; fetches
// are at least minRefresh apart. A failed fetch falls back to cached keys
// fetched within MaxKeyCacheTTL.
func (k *keySet) get(ctx context.Context, kid string) (*verificationKey, error) {
	key, fresh, mayFetch, unavailable := k.lookup(kid)
	if key != nil && (fresh || !mayFetch) {
		return key, nil
	}
	if !mayFetch {
		if unavailable {
			return nil, fmt.Errorf("%w: waiting before fetching the keys again", ErrKeysUnavailable)
		}
		return nil, k.unknown(kid)
	}
	err := k.refresh(ctx)
	if key, _, _, _ = k.lookup(kid); key != nil {
		return key, nil // a stale key rather than fail every request
	}
	if err != nil {
		return nil, err
	}
	return nil, k.unknown(kid)
}

// unknown is the error for a kid with no usable key: ErrUnsupportedAlgorithm
// when it names an ML-DSA key this Go release can't verify.
func (k *keySet) unknown(kid string) error {
	k.mu.Lock()
	alg, ok := k.pq.unsupported[kid]
	k.mu.Unlock()
	if ok {
		return fmt.Errorf("%w: %s needs Go 1.27 or later", ErrUnsupportedAlgorithm, alg)
	}
	return ErrUnknownKey
}

// lookup returns the cached key for kid, whether every key set was read
// within the TTL, whether a fetch may be made now, and whether the keys are
// unavailable (none cached, or the last fetch failed).
func (k *keySet) lookup(kid string) (key *verificationKey, fresh, mayFetch, unavailable bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	now := k.now()
	if k.classic.usable(now) {
		key = k.classic.keys[kid]
	}
	if key == nil && k.pq.usable(now) {
		key = k.pq.keys[kid]
	}
	fresh = !k.fetchedAt.IsZero() && now.Sub(k.fetchedAt) < k.freshFor
	cooledDown := k.inFlight || k.lastAttempt.IsZero() || now.Sub(k.lastAttempt) >= k.minRefresh
	mayFetch = cooledDown && (key == nil || !fresh)
	unavailable = !k.classic.usable(now) || k.lastErr != nil
	return key, fresh, mayFetch, unavailable
}

// refresh fetches the key sets. Concurrent callers wait for one fetch and
// share its outcome.
func (k *keySet) refresh(ctx context.Context) error {
	k.mu.Lock()
	generation := k.generation
	k.mu.Unlock()

	k.fetchMu.Lock()
	defer k.fetchMu.Unlock()

	k.mu.Lock()
	if k.generation != generation {
		err := k.lastErr // a fetch completed while this caller waited
		k.mu.Unlock()
		return err
	}
	k.lastAttempt, k.inFlight = k.now(), true
	k.mu.Unlock()

	classic, pq, err := k.fetchAll(ctx)
	k.mu.Lock()
	now := k.now()
	if classic != nil {
		k.classic = *classic
		k.classic.fetchedAt = now
	}
	if pq != nil {
		k.pq = *pq
		k.pq.fetchedAt = now
	}
	if err == nil {
		k.fetchedAt, k.freshFor = now, min(k.classic.ttl, k.pq.ttl)
	}
	k.inFlight, k.lastErr = false, err
	k.generation++
	k.mu.Unlock()
	return err
}

// fetchAll reads the EC key set and, when the issuer's discovery document
// names pq_jwks_uri, the ML-DSA one. A set it could not read comes back nil.
func (k *keySet) fetchAll(ctx context.Context) (classic, pq *publishedKeys, err error) {
	jwksURL, pqURL, origin := k.jwksURL, "", ""
	if k.discoveryURL != "" {
		meta, err := k.discover(ctx)
		if err != nil {
			return nil, nil, fmt.Errorf("%w: %w", ErrKeysUnavailable, err)
		}
		if jwksURL == "" {
			jwksURL = meta.JWKSURI
		}
		pqURL, origin = meta.PQJWKSURI, meta.JWKSURI
	}
	var errs []error
	if classic, err = k.fetchSet(ctx, jwksURL, false); err != nil {
		errs = append(errs, err)
	}
	switch {
	case pqURL == "":
		pq = &publishedKeys{ttl: MaxKeyCacheTTL} // post-quantum is off: no ML-DSA keys
	case !sameOrigin(pqURL, origin):
		errs = append(errs, fmt.Errorf("pq_jwks_uri %q is not on the origin of jwks_uri %q", pqURL, origin))
	default:
		if pq, err = k.fetchSet(ctx, pqURL, true); err != nil {
			errs = append(errs, err)
		}
	}
	if err := errors.Join(errs...); err != nil {
		return classic, pq, fmt.Errorf("%w: %w", ErrKeysUnavailable, err)
	}
	return classic, pq, nil
}

// providerMetadata is the part of the discovery document the verifier reads.
type providerMetadata struct {
	Issuer    string `json:"issuer"`
	JWKSURI   string `json:"jwks_uri"`
	PQJWKSURI string `json:"pq_jwks_uri"` // a Qeet ID extension, absent with post-quantum off
}

// discover reads the issuer's discovery document, which must name the
// verifier's issuer (OpenID Connect Discovery 1.0 §4.3).
func (k *keySet) discover(ctx context.Context) (*providerMetadata, error) {
	var meta providerMetadata
	if _, err := k.getJSON(ctx, k.discoveryURL, &meta, false); err != nil {
		return nil, err
	}
	if meta.Issuer != k.issuer {
		return nil, fmt.Errorf("the discovery document names the issuer %q, not %q", meta.Issuer, k.issuer)
	}
	if meta.JWKSURI == "" {
		return nil, errors.New("the discovery document has no jwks_uri")
	}
	return &meta, nil
}

// fetchSet reads the key set at url, keeping its AKP (ML-DSA) keys when pq is
// set and its EC keys otherwise.
func (k *keySet) fetchSet(ctx context.Context, url string, pq bool) (*publishedKeys, error) {
	if !secureURL(url) {
		return nil, fmt.Errorf("the key set %q must use https", url)
	}
	var doc struct {
		Keys []jwk `json:"keys"`
	}
	header, err := k.getJSON(ctx, url, &doc, pq)
	if err != nil {
		return nil, err
	}
	set := &publishedKeys{keys: map[string]*verificationKey{}, unsupported: map[string]string{}, ttl: k.cacheTTL(header)}
	for _, j := range doc.Keys {
		if j.Kid == "" || (j.Kty == "AKP") != pq {
			continue
		}
		key, err := j.verificationKey()
		switch {
		case err == nil:
			set.keys[j.Kid] = key
		case errors.Is(err, errMLDSAUnavailable):
			set.unsupported[j.Kid] = j.Alg
		}
	}
	if !pq && len(set.keys) == 0 {
		return nil, fmt.Errorf("%s holds no usable key", url)
	}
	return set, nil
}

// cacheTTL is how long a key set may be cached: its Cache-Control max-age,
// else WithKeyCacheTTL or DefaultKeyCacheTTL; the shorter where both are set,
// kept between MinKeyCacheTTL and MaxKeyCacheTTL.
func (k *keySet) cacheTTL(header http.Header) time.Duration {
	ttl, ok := maxAge(header)
	switch {
	case !ok && k.ttlLimit > 0:
		ttl = k.ttlLimit
	case !ok:
		ttl = DefaultKeyCacheTTL
	case k.ttlLimit > 0:
		ttl = min(ttl, k.ttlLimit)
	}
	return max(min(ttl, MaxKeyCacheTTL), MinKeyCacheTTL)
}

// maxAge reads the Cache-Control header's max-age; no-store and no-cache
// count as zero.
func maxAge(header http.Header) (age time.Duration, ok bool) {
	for directive := range strings.SplitSeq(strings.Join(header.Values("Cache-Control"), ","), ",") {
		name, value, _ := strings.Cut(strings.TrimSpace(directive), "=")
		switch {
		case strings.EqualFold(name, "no-store"), strings.EqualFold(name, "no-cache"):
			return 0, true
		case strings.EqualFold(name, "max-age") && !ok:
			secs, err := strconv.ParseInt(strings.Trim(value, `"`), 10, 64)
			if err == nil && secs >= 0 {
				age, ok = time.Duration(min(secs, int64(MaxKeyCacheTTL/time.Second)))*time.Second, true
			}
		}
	}
	return age, ok
}

// sameOrigin reports whether a and b share scheme and host.
func sameOrigin(a, b string) bool {
	ua, errA := url.Parse(a)
	ub, errB := url.Parse(b)
	return errA == nil && errB == nil && ua.Host != "" &&
		strings.EqualFold(ua.Scheme, ub.Scheme) && strings.EqualFold(ua.Host, ub.Host)
}

// client is the verifier's HTTP client, refusing a redirect to plain http and,
// with pinOrigin, one off the first URL's origin.
func (k *keySet) client(pinOrigin bool) *http.Client {
	hc := *k.hc
	next := k.hc.CheckRedirect
	hc.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		to := req.URL.String()
		if !secureURL(to) || (pinOrigin && !sameOrigin(to, via[0].URL.String())) {
			return fmt.Errorf("refused a redirect to %s", req.URL.Redacted())
		}
		if next != nil {
			return next(req, via)
		}
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		return nil
	}
	return &hc
}

func (k *keySet) getJSON(ctx context.Context, url string, v any, pinOrigin bool) (http.Header, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", version.UserAgent())
	resp, err := k.client(pinOrigin).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s answered %d", url, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxJWKSBytes))
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(body, v); err != nil {
		return nil, fmt.Errorf("decode %s: %w", url, err)
	}
	return resp.Header, nil
}

type jwk struct {
	Kty string `json:"kty"`
	Crv string `json:"crv"`
	X   string `json:"x"`
	Y   string `json:"y"`
	Pub string `json:"pub"` // an AKP (ML-DSA) key's public key
	Kid string `json:"kid"`
	Use string `json:"use"`
	Alg string `json:"alg"`
}

// verificationKey is a published key and the one algorithm it verifies.
type verificationKey struct {
	alg    string
	verify func(signingInput, sig []byte) bool
}

// verificationKey converts a signing JWK: an EC P-256 key verifies ES256, an
// AKP key (RFC 9964) the ML-DSA algorithm it names. Other keys are rejected.
func (j jwk) verificationKey() (*verificationKey, error) {
	if j.Use != "" && j.Use != "sig" {
		return nil, errors.New("not a signing key")
	}
	if j.Kty == "AKP" {
		if !isMLDSA(j.Alg) {
			return nil, errors.New("not an ML-DSA-65 or ML-DSA-87 key")
		}
		raw, err := base64.RawURLEncoding.DecodeString(j.Pub)
		if err != nil {
			return nil, errors.New("malformed public key")
		}
		verify, err := mldsaVerifier(j.Alg, raw)
		if err != nil {
			return nil, err
		}
		return &verificationKey{alg: j.Alg, verify: verify}, nil
	}
	pub, err := j.publicKey()
	if err != nil {
		return nil, err
	}
	return &verificationKey{alg: algES256, verify: func(input, sig []byte) bool { return verifyES256(pub, input, sig) }}, nil
}

// publicKey converts an EC P-256 signing JWK to a public key. Keys for other
// curves, algorithms or uses are rejected.
func (j jwk) publicKey() (*ecdsa.PublicKey, error) {
	if j.Kty != "EC" || j.Crv != "P-256" || (j.Alg != "" && j.Alg != algES256) || (j.Use != "" && j.Use != "sig") {
		return nil, errors.New("not an ES256 signing key")
	}
	x, err1 := base64.RawURLEncoding.DecodeString(j.X)
	y, err2 := base64.RawURLEncoding.DecodeString(j.Y)
	if err1 != nil || err2 != nil || len(x) > 32 || len(y) > 32 {
		return nil, errors.New("malformed coordinates")
	}
	point := make([]byte, 65)
	point[0] = 4 // uncompressed
	copy(point[1+32-len(x):33], x)
	copy(point[33+32-len(y):], y)
	return ecdsa.ParseUncompressedPublicKey(elliptic.P256(), point)
}
