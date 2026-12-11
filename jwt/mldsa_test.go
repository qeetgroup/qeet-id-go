//go:build go1.27

package jwt

import (
	"context"
	"crypto/mldsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// pqSigner holds an ML-DSA key published under kid, as jwks-pq.json publishes it.
type pqSigner struct {
	kid, alg string
	key      *mldsa.PrivateKey
}

func newPQSigner(t *testing.T, kid, alg string) *pqSigner {
	t.Helper()
	params := mldsa.MLDSA65()
	if alg == algMLDSA87 {
		params = mldsa.MLDSA87()
	}
	k, err := mldsa.GenerateKey(params)
	if err != nil {
		t.Fatal(err)
	}
	return &pqSigner{kid: kid, alg: alg, key: k}
}

func (s *pqSigner) jwk() map[string]string {
	return map[string]string{
		"kty": "AKP", "alg": s.alg, "use": "sig", "kid": s.kid,
		"pub": base64.RawURLEncoding.EncodeToString(s.key.PublicKey().Bytes()),
	}
}

// sign builds a compact JWS the way the server signs ML-DSA: pure, empty context (RFC 9964).
func (s *pqSigner) sign(t *testing.T, header map[string]any, claims map[string]any) string {
	t.Helper()
	if header == nil {
		header = map[string]any{"alg": s.alg, "typ": "JWT", "kid": s.kid}
	}
	input := b64(header) + "." + b64(claims)
	sig, err := s.key.Sign(nil, []byte(input), nil)
	if err != nil {
		t.Fatal(err)
	}
	return input + "." + base64.RawURLEncoding.EncodeToString(sig)
}

// pqJWKS serves keys at /.well-known/jwks-pq.json and counts nothing.
func pqJWKS(t *testing.T, keys ...map[string]string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/.well-known/jwks-pq.json" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": keys})
	}))
	t.Cleanup(srv.Close)
	return srv
}

func pqVerifier(t *testing.T, srv *httptest.Server, clk *clock) *Verifier {
	t.Helper()
	v, err := NewVerifier(testIssuer, testAudience, WithPostQuantum(), WithJWKSURL(srv.URL+"/.well-known/jwks-pq.json"), WithClock(clk.Now))
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestVerifyMLDSATokens(t *testing.T) {
	ec := newSigner(t, "ec")
	pq65, pq87 := newPQSigner(t, "pq65", algMLDSA65), newPQSigner(t, "pq87", algMLDSA87)
	srv := pqJWKS(t, ec.jwk(), pq65.jwk(), pq87.jwk())
	clk := &clock{now: time.Now()}
	v := pqVerifier(t, srv, clk)
	for name, token := range map[string]string{
		"ML-DSA-65": pq65.sign(t, nil, accessClaims(clk.Now())),
		"ML-DSA-87": pq87.sign(t, nil, accessClaims(clk.Now())),
		"ES256":     ec.sign(t, nil, accessClaims(clk.Now())),
	} {
		c, err := v.Verify(context.Background(), token)
		if err != nil || c.UserID != "u-1" {
			t.Errorf("%s: %+v %v", name, c, err)
		}
	}
}

func TestMLDSARefusals(t *testing.T) {
	ec := newSigner(t, "ec")
	pq65, pq87 := newPQSigner(t, "pq65", algMLDSA65), newPQSigner(t, "pq87", algMLDSA87)
	forger := newPQSigner(t, "pq65", algMLDSA65)
	srv := pqJWKS(t, ec.jwk(), pq65.jwk(), pq87.jwk())
	clk := &clock{now: time.Now()}
	v := pqVerifier(t, srv, clk)
	good := pq65.sign(t, nil, accessClaims(clk.Now()))
	parts := strings.Split(good, ".")
	sig, _ := base64.RawURLEncoding.DecodeString(parts[2])
	flipped := append([]byte(nil), sig...)
	flipped[7] ^= 1
	for _, c := range []struct {
		name  string
		token string
		want  error
	}{
		{"another key with the same kid", forger.sign(t, nil, accessClaims(clk.Now())), ErrInvalidSignature},
		{"a flipped bit", parts[0] + "." + parts[1] + "." + base64.RawURLEncoding.EncodeToString(flipped), ErrInvalidSignature},
		{"a truncated signature", parts[0] + "." + parts[1] + "." + base64.RawURLEncoding.EncodeToString(sig[:64]), ErrInvalidSignature},
		{"changed claims", parts[0] + "." + b64(map[string]any{"iss": testIssuer, "aud": testAudience, "sub": "admin", "exp": clk.Now().Add(time.Hour).Unix()}) + "." + parts[2], ErrInvalidSignature},
		{"ML-DSA-65 naming the ML-DSA-87 key", pq65.sign(t, map[string]any{"alg": algMLDSA65, "kid": "pq87"}, accessClaims(clk.Now())), ErrUnsupportedAlgorithm},
		{"ML-DSA-65 naming the EC key", pq65.sign(t, map[string]any{"alg": algMLDSA65, "kid": "ec"}, accessClaims(clk.Now())), ErrUnsupportedAlgorithm},
		{"ES256 naming an ML-DSA key", ec.sign(t, map[string]any{"alg": "ES256", "kid": "pq65"}, accessClaims(clk.Now())), ErrUnsupportedAlgorithm},
		{"ML-DSA-44", pq65.sign(t, map[string]any{"alg": "ML-DSA-44", "kid": "pq65"}, accessClaims(clk.Now())), ErrUnsupportedAlgorithm},
		{"alg none", b64(map[string]any{"alg": "none", "kid": "pq65"}) + "." + parts[1] + ".", ErrUnsupportedAlgorithm},
		{"expired", pq65.sign(t, nil, accessClaims(clk.Now().Add(-time.Hour))), ErrExpired},
	} {
		if _, err := v.Verify(context.Background(), c.token); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
		}
	}
}

func TestAKPKeysAreCheckedBeforeUse(t *testing.T) {
	pq := newPQSigner(t, "pq", algMLDSA65)
	for name, mut := range map[string]func(map[string]string){
		"no alg":        func(m map[string]string) { delete(m, "alg") },
		"ML-DSA-44":     func(m map[string]string) { m["alg"] = "ML-DSA-44" },
		"wrong size":    func(m map[string]string) { m["alg"] = algMLDSA87 },
		"bad base64":    func(m map[string]string) { m["pub"] = "!!" },
		"an encryption": func(m map[string]string) { m["use"] = "enc" },
	} {
		m := pq.jwk()
		mut(m)
		k := jwk{Kty: m["kty"], Pub: m["pub"], Kid: m["kid"], Use: m["use"], Alg: m["alg"]}
		if _, err := k.verificationKey(); err == nil {
			t.Errorf("%s: accepted %v", name, m)
		}
	}
}

func TestWithPostQuantumReadsThePQKeySet(t *testing.T) {
	v, err := NewVerifier(testIssuer, testAudience, WithPostQuantum())
	if err != nil {
		t.Fatal(err)
	}
	if v.keys.url != DefaultPQJWKSURL {
		t.Errorf("key set %s, want %s", v.keys.url, DefaultPQJWKSURL)
	}
	plain, err := NewVerifier(testIssuer, testAudience)
	if err != nil {
		t.Fatal(err)
	}
	if plain.keys.url != DefaultJWKSURL {
		t.Errorf("key set %s, want %s", plain.keys.url, DefaultJWKSURL)
	}
}
