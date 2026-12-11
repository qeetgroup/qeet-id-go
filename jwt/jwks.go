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
	"sync"
	"time"

	"github.com/qeetgroup/qeet-id-go/internal/version"
)

const maxJWKSBytes = 1 << 20

// keySet caches the published signing keys.
type keySet struct {
	url        string
	hc         *http.Client
	now        func() time.Time
	ttl        time.Duration
	minRefresh time.Duration

	mu          sync.Mutex
	keys        map[string]*verificationKey
	unsupported map[string]string // kid -> ML-DSA alg this Go release can't verify
	fetchedAt   time.Time
	lastAttempt time.Time
	inFlight    bool   // a fetch is running; callers wait for it
	generation  uint64 // completed fetches, successful or not
	lastErr     error  // the last fetch's error, nil on success

	fetchMu sync.Mutex // one fetch at a time; waiters reuse its result
}

// get returns the key named kid. It fetches the key set when there is none,
// when the cached one is older than the TTL, or when kid is unknown; fetches
// are at least minRefresh apart. A failed fetch falls back to the cached keys
// when they hold kid.
func (k *keySet) get(ctx context.Context, kid string) (*verificationKey, error) {
	key, fresh, empty, mayFetch := k.lookup(kid)
	if key != nil && fresh {
		return key, nil
	}
	if !mayFetch {
		switch {
		case key != nil:
			return key, nil
		case empty:
			return nil, fmt.Errorf("%w: waiting before fetching the keys again", ErrKeysUnavailable)
		}
		return nil, k.unknown(kid)
	}
	if err := k.refresh(ctx); err != nil {
		if key != nil {
			return key, nil // serve the stale key rather than fail every request
		}
		return nil, err
	}
	if key, _, _, _ = k.lookup(kid); key != nil {
		return key, nil
	}
	return nil, k.unknown(kid)
}

// unknown is the error for a kid with no usable key: ErrUnsupportedAlgorithm
// when it names an ML-DSA key this Go release can't verify.
func (k *keySet) unknown(kid string) error {
	k.mu.Lock()
	alg, ok := k.unsupported[kid]
	k.mu.Unlock()
	if ok {
		return fmt.Errorf("%w: %s needs Go 1.27 or later", ErrUnsupportedAlgorithm, alg)
	}
	return ErrUnknownKey
}

// lookup returns the cached key for kid, whether the cache is within its TTL,
// whether it is empty, and whether a fetch may be made now.
func (k *keySet) lookup(kid string) (key *verificationKey, fresh, empty, mayFetch bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	now := k.now()
	key = k.keys[kid]
	empty = k.keys == nil
	fresh = !empty && now.Sub(k.fetchedAt) < k.ttl
	cooledDown := k.inFlight || k.lastAttempt.IsZero() || now.Sub(k.lastAttempt) >= k.minRefresh
	mayFetch = cooledDown && (empty || key == nil || !fresh)
	return key, fresh, empty, mayFetch
}

// refresh fetches the key set. Concurrent callers wait for one fetch and share
// its outcome.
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

	keys, unsupported, err := k.fetch(ctx)
	if err != nil {
		err = fmt.Errorf("%w: %w", ErrKeysUnavailable, err)
	}
	k.mu.Lock()
	k.inFlight, k.lastErr = false, err
	k.generation++
	if err == nil {
		k.keys, k.unsupported, k.fetchedAt = keys, unsupported, k.now()
	}
	k.mu.Unlock()
	return err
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

func (k *keySet) fetch(ctx context.Context) (map[string]*verificationKey, map[string]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, k.url, nil)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", version.UserAgent())
	resp, err := k.hc.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, nil, fmt.Errorf("GET %s answered %d", k.url, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxJWKSBytes))
	if err != nil {
		return nil, nil, err
	}
	var doc struct {
		Keys []jwk `json:"keys"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, nil, fmt.Errorf("decode JWKS: %w", err)
	}
	keys := make(map[string]*verificationKey, len(doc.Keys))
	unsupported := map[string]string{}
	for _, j := range doc.Keys {
		if j.Kid == "" {
			continue
		}
		key, err := j.verificationKey()
		switch {
		case err == nil:
			keys[j.Kid] = key
		case errors.Is(err, errMLDSAUnavailable):
			unsupported[j.Kid] = j.Alg
		}
	}
	if len(keys) == 0 && len(unsupported) == 0 {
		return nil, nil, errors.New("the JWKS holds no usable key")
	}
	return keys, unsupported, nil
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
