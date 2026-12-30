//go:build go1.27

package jwt

import (
	"context"
	"crypto/hmac"
	"crypto/mldsa"
	"crypto/sha256"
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

func TestVerifyMLDSATokens(t *testing.T) {
	ec := newSigner(t, "ec")
	pq65, pq87 := newPQSigner(t, "pq65", algMLDSA65), newPQSigner(t, "pq87", algMLDSA87)
	is := newIssuerServer(t, true, ec.jwk(), pq65.jwk(), pq87.jwk())
	clk := &clock{now: time.Now()}
	v := newPQTestVerifier(t, is, clk)
	for name, token := range map[string]string{
		"ML-DSA-65": pq65.sign(t, nil, is.claims(clk.Now())),
		"ML-DSA-87": pq87.sign(t, nil, is.claims(clk.Now())),
		"ES256":     ec.sign(t, nil, is.claims(clk.Now())),
	} {
		c, err := v.Verify(context.Background(), token)
		if err != nil || c.UserID != "u-1" {
			t.Errorf("%s: %+v %v", name, c, err)
		}
	}
	if d, j, pq := is.fetched(pathDiscovery), is.fetched(pathJWKS), is.fetched(pathPQJWKS); d != 1 || j != 1 || pq != 1 {
		t.Errorf("fetches: discovery %d, jwks %d, jwks-pq %d; want 1 each", d, j, pq)
	}
}

func TestMLDSARefusals(t *testing.T) {
	ec := newSigner(t, "ec")
	pq65, pq87 := newPQSigner(t, "pq65", algMLDSA65), newPQSigner(t, "pq87", algMLDSA87)
	forger := newPQSigner(t, "pq65", algMLDSA65)
	is := newIssuerServer(t, true, ec.jwk(), pq65.jwk(), pq87.jwk())
	clk := &clock{now: time.Now()}
	v := newPQTestVerifier(t, is, clk)
	claims := is.claims(clk.Now())
	good := pq65.sign(t, nil, claims)
	parts := strings.Split(good, ".")
	sig, _ := base64.RawURLEncoding.DecodeString(parts[2])
	flipped := append([]byte(nil), sig...)
	flipped[7] ^= 1
	hs256 := b64(map[string]any{"alg": "HS256", "kid": "pq65"}) + "." + parts[1]
	mac := hmac.New(sha256.New, []byte(pq65.jwk()["pub"]))
	mac.Write([]byte(hs256))
	tampered := is.claims(clk.Now())
	tampered["sub"] = "admin"
	for _, c := range []struct {
		name  string
		token string
		want  error
	}{
		{"another key with the same kid", forger.sign(t, nil, claims), ErrInvalidSignature},
		{"a flipped bit", parts[0] + "." + parts[1] + "." + base64.RawURLEncoding.EncodeToString(flipped), ErrInvalidSignature},
		{"a truncated signature", parts[0] + "." + parts[1] + "." + base64.RawURLEncoding.EncodeToString(sig[:64]), ErrInvalidSignature},
		{"changed claims", parts[0] + "." + b64(tampered) + "." + parts[2], ErrInvalidSignature},
		{"ML-DSA-87 signature under an ML-DSA-65 header", pq87.sign(t, map[string]any{"alg": algMLDSA65, "kid": "pq87"}, claims), ErrInvalidSignature},
		{"ML-DSA-65 naming the ML-DSA-87 key", pq65.sign(t, map[string]any{"alg": algMLDSA65, "kid": "pq87"}, claims), ErrUnsupportedAlgorithm},
		{"ML-DSA-87 naming the ML-DSA-65 key", pq87.sign(t, map[string]any{"alg": algMLDSA87, "kid": "pq65"}, claims), ErrUnsupportedAlgorithm},
		{"ML-DSA-65 naming the EC key", pq65.sign(t, map[string]any{"alg": algMLDSA65, "kid": "ec"}, claims), ErrUnsupportedAlgorithm},
		{"ES256 naming an ML-DSA key", ec.sign(t, map[string]any{"alg": "ES256", "kid": "pq65"}, claims), ErrUnsupportedAlgorithm},
		{"ML-DSA-44", pq65.sign(t, map[string]any{"alg": "ML-DSA-44", "kid": "pq65"}, claims), ErrUnsupportedAlgorithm},
		{"alg none", b64(map[string]any{"alg": "none", "kid": "pq65"}) + "." + parts[1] + ".", ErrUnsupportedAlgorithm},
		{"alg HS256 keyed with the public key", hs256 + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), ErrUnsupportedAlgorithm},
		{"a jku header", pq65.sign(t, map[string]any{"alg": algMLDSA65, "kid": "elsewhere", "jku": is.URL + pathPQJWKS}, claims), ErrUnknownKey},
		{"expired", pq65.sign(t, nil, is.claims(clk.Now().Add(-time.Hour))), ErrExpired},
	} {
		if _, err := v.Verify(context.Background(), c.token); !errors.Is(err, c.want) || !errors.Is(err, ErrInvalidToken) {
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
		}
	}
}

func TestMLDSAOrganizationCheck(t *testing.T) {
	pq := newPQSigner(t, "pq65", algMLDSA65)
	is := newIssuerServer(t, true, newSigner(t, "ec").jwk(), pq.jwk())
	clk := &clock{now: time.Now()}
	v := newPQTestVerifier(t, is, clk, WithOrganizations("t-1"))
	ctx := context.Background()
	if c, err := v.Verify(ctx, pq.sign(t, nil, is.claims(clk.Now()))); err != nil || c.OrganizationID != "t-1" {
		t.Fatalf("our ML-DSA token: %+v %v", c, err)
	}
	other := is.claims(clk.Now())
	other["organization_id"] = "t-2"
	if _, err := v.Verify(ctx, pq.sign(t, nil, other)); !errors.Is(err, ErrOrganizationMismatch) {
		t.Errorf("another organization's ML-DSA token: %v, want ErrOrganizationMismatch", err)
	}
}

func TestMLDSAWithPostQuantumOff(t *testing.T) {
	ec, pq := newSigner(t, "ec"), newPQSigner(t, "pq65", algMLDSA65)
	is := newIssuerServer(t, false, ec.jwk(), pq.jwk())
	clk := &clock{now: time.Now()}
	v := newPQTestVerifier(t, is, clk)
	ctx := context.Background()
	if _, err := v.Verify(ctx, ec.sign(t, nil, is.claims(clk.Now()))); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Verify(ctx, pq.sign(t, nil, is.claims(clk.Now()))); !errors.Is(err, ErrUnknownKey) {
		t.Fatalf("ML-DSA token with post-quantum off: %v, want ErrUnknownKey", err)
	}
	if n := is.fetched(pathPQJWKS); n != 0 {
		t.Errorf("read jwks-pq.json %d times with no pq_jwks_uri", n)
	}
}

func TestUnknownMLDSAKidRefreshesOnce(t *testing.T) {
	ec := newSigner(t, "ec")
	oldKey, newKey, stranger := newPQSigner(t, "pq-old", algMLDSA65), newPQSigner(t, "pq-new", algMLDSA87), newPQSigner(t, "pq-random", algMLDSA65)
	is := newIssuerServer(t, true, ec.jwk(), oldKey.jwk())
	clk := &clock{now: time.Now()}
	v := newPQTestVerifier(t, is, clk)
	ctx := context.Background()
	if _, err := v.Verify(ctx, oldKey.sign(t, nil, is.claims(clk.Now()))); err != nil {
		t.Fatal(err)
	}

	// A key published ahead of signing is picked up by one refresh.
	is.publish(ec.jwk(), newKey.jwk(), oldKey.jwk())
	clk.add(2 * time.Minute)
	if _, err := v.Verify(ctx, newKey.sign(t, nil, is.claims(clk.Now()))); err != nil {
		t.Fatalf("new key: %v", err)
	}
	if d, pq := is.fetched(pathDiscovery), is.fetched(pathPQJWKS); d != 2 || pq != 2 {
		t.Fatalf("fetches: discovery %d, jwks-pq %d; want 2, 2", d, pq)
	}

	// A kid that is never published refreshes once, then fails.
	clk.add(2 * time.Minute)
	for range 50 {
		if _, err := v.Verify(ctx, stranger.sign(t, nil, is.claims(clk.Now()))); !errors.Is(err, ErrUnknownKey) {
			t.Fatalf("unknown kid: %v", err)
		}
	}
	if pq := is.fetched(pathPQJWKS); pq != 3 {
		t.Fatalf("50 unknown kids read jwks-pq.json %d times in all, want 3", pq)
	}

	// A key retired early is refused once the cache is refreshed.
	is.publish(ec.jwk(), newKey.jwk())
	clk.add(MaxKeyCacheTTL) // the key sets send max-age=3600
	if _, err := v.Verify(ctx, oldKey.sign(t, nil, is.claims(clk.Now()))); !errors.Is(err, ErrUnknownKey) {
		t.Fatalf("retired key: %v, want ErrUnknownKey", err)
	}
}

func TestPostQuantumTurnedOnAndOff(t *testing.T) {
	ec, pq := newSigner(t, "ec"), newPQSigner(t, "pq87", algMLDSA87)
	is := newIssuerServer(t, false, ec.jwk())
	clk := &clock{now: time.Now()}
	v := newPQTestVerifier(t, is, clk)
	ctx := context.Background()
	if _, err := v.Verify(ctx, ec.sign(t, nil, is.claims(clk.Now()))); err != nil {
		t.Fatal(err)
	}

	is.setPQ(true)
	is.publish(ec.jwk(), pq.jwk())
	clk.add(2 * time.Minute)
	if _, err := v.Verify(ctx, pq.sign(t, nil, is.claims(clk.Now()))); err != nil {
		t.Fatalf("after post-quantum was turned on: %v", err)
	}

	is.setPQ(false)
	clk.add(MaxKeyCacheTTL) // the key sets send max-age=3600
	if _, err := v.Verify(ctx, pq.sign(t, nil, is.claims(clk.Now()))); !errors.Is(err, ErrUnknownKey) {
		t.Fatalf("after post-quantum was turned off: %v, want ErrUnknownKey", err)
	}
	if _, err := v.Verify(ctx, ec.sign(t, nil, is.claims(clk.Now()))); err != nil {
		t.Fatal(err)
	}
}

func TestPQKeySetDownKeepsES256(t *testing.T) {
	ec, pq := newSigner(t, "ec"), newPQSigner(t, "pq65", algMLDSA65)
	is := newIssuerServer(t, true, ec.jwk(), pq.jwk())
	is.setDown(pathPQJWKS, true)
	clk := &clock{now: time.Now()}
	v := newPQTestVerifier(t, is, clk)
	ctx := context.Background()
	if _, err := v.Verify(ctx, ec.sign(t, nil, is.claims(clk.Now()))); err != nil {
		t.Fatalf("ES256 with jwks-pq.json down: %v", err)
	}
	_, err := v.Verify(ctx, pq.sign(t, nil, is.claims(clk.Now())))
	if !errors.Is(err, ErrKeysUnavailable) || errors.Is(err, ErrInvalidToken) {
		t.Fatalf("ML-DSA with jwks-pq.json down: %v, want ErrKeysUnavailable", err)
	}
	is.setDown(pathPQJWKS, false)
	clk.add(DefaultMinRefreshInterval)
	if _, err := v.Verify(ctx, pq.sign(t, nil, is.claims(clk.Now()))); err != nil {
		t.Fatalf("ML-DSA once jwks-pq.json is back: %v", err)
	}
}

func TestPostQuantumInAnyOptionOrder(t *testing.T) {
	ec, pq := newSigner(t, "ec"), newPQSigner(t, "pq65", algMLDSA65)
	is := newIssuerServer(t, true, ec.jwk(), pq.jwk())
	clk := &clock{now: time.Now()}
	jwks := WithJWKSURL(is.URL + pathJWKS)
	for name, opts := range map[string][]Option{
		"first": {WithPostQuantum(), WithClock(clk.Now), jwks},
		"last":  {WithClock(clk.Now), jwks, WithPostQuantum()},
	} {
		v, err := NewVerifier(is.URL, testAudience, opts...)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := v.Verify(context.Background(), pq.sign(t, nil, is.claims(clk.Now()))); err != nil {
			t.Errorf("WithPostQuantum %s: %v", name, err)
		}
	}
}

func TestMLDSAOnlyWithPostQuantum(t *testing.T) {
	ec, pq := newSigner(t, "ec"), newPQSigner(t, "pq65", algMLDSA65)
	is := newIssuerServer(t, true, ec.jwk(), pq.jwk())
	clk := &clock{now: time.Now()}
	// Even pointed at the list holding the ML-DSA keys, it loads none.
	v, err := NewVerifier(is.URL, testAudience, WithJWKSURL(is.URL+pathPQJWKS), WithClock(clk.Now))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := v.Verify(ctx, pq.sign(t, nil, is.claims(clk.Now()))); !errors.Is(err, ErrUnsupportedAlgorithm) {
		t.Fatalf("ML-DSA without WithPostQuantum: %v, want ErrUnsupportedAlgorithm", err)
	}
	if n := is.fetched(pathPQJWKS); n != 0 {
		t.Fatalf("fetched keys for a refused algorithm (%d)", n)
	}
	if _, err := v.Verify(ctx, ec.sign(t, nil, is.claims(clk.Now()))); err != nil {
		t.Fatal(err)
	}
	if len(v.keys.pq.keys) != 0 || v.keys.classic.keys["pq65"] != nil {
		t.Errorf("ML-DSA keys loaded without WithPostQuantum: %v %v", v.keys.pq.keys, v.keys.classic.keys)
	}
}

func TestPQKeySetMustShareTheOriginOfJWKS(t *testing.T) {
	ec, pq := newSigner(t, "ec"), newPQSigner(t, "pq65", algMLDSA65)
	elsewhere := newIssuerServer(t, true, ec.jwk(), pq.jwk())
	is := newIssuerServer(t, true, ec.jwk(), pq.jwk())
	is.pqURL = elsewhere.URL + pathPQJWKS
	clk := &clock{now: time.Now()}
	v := newPQTestVerifier(t, is, clk)
	ctx := context.Background()
	if _, err := v.Verify(ctx, ec.sign(t, nil, is.claims(clk.Now()))); err != nil {
		t.Fatalf("ES256: %v", err)
	}
	if _, err := v.Verify(ctx, pq.sign(t, nil, is.claims(clk.Now()))); !errors.Is(err, ErrKeysUnavailable) {
		t.Fatalf("ML-DSA from another origin: %v, want ErrKeysUnavailable", err)
	}
	if n := elsewhere.fetched(pathPQJWKS); n != 0 {
		t.Errorf("read a pq_jwks_uri on another origin %d times", n)
	}
	k := &keySet{hc: http.DefaultClient}
	if _, err := k.fetchSet(ctx, "http://id.example.com"+pathPQJWKS, true); err == nil {
		t.Error("read an ML-DSA key set over plain http")
	}
}

func TestPQKeySetRedirectsStayOnItsOrigin(t *testing.T) {
	ec, pq := newSigner(t, "ec"), newPQSigner(t, "pq65", algMLDSA65)
	elsewhere := newIssuerServer(t, true, ec.jwk(), pq.jwk())
	is := newIssuerServer(t, true, ec.jwk(), pq.jwk())
	is.redirects[pathPQJWKS] = elsewhere.URL + pathPQJWKS
	clk := &clock{now: time.Now()}
	v := newPQTestVerifier(t, is, clk)
	ctx := context.Background()
	if _, err := v.Verify(ctx, ec.sign(t, nil, is.claims(clk.Now()))); err != nil {
		t.Fatalf("ES256: %v", err)
	}
	if _, err := v.Verify(ctx, pq.sign(t, nil, is.claims(clk.Now()))); !errors.Is(err, ErrKeysUnavailable) {
		t.Fatalf("ML-DSA keys redirected off origin: %v, want ErrKeysUnavailable", err)
	}
	if n := elsewhere.fetched(pathPQJWKS); n != 0 {
		t.Errorf("followed the redirect to another origin %d times", n)
	}
}

func TestEachKeySetGivesOnlyItsOwnKeys(t *testing.T) {
	ec, pq := newSigner(t, "ec"), newPQSigner(t, "pq65", algMLDSA65)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{ec.jwk(), pq.jwk()}})
	}))
	t.Cleanup(srv.Close)
	k := &keySet{hc: srv.Client()}
	classic, err := k.fetchSet(context.Background(), srv.URL, false)
	if err != nil || classic.keys["ec"] == nil || classic.keys["pq65"] != nil {
		t.Errorf("EC set: %v %v", classic, err)
	}
	pqSet, err := k.fetchSet(context.Background(), srv.URL, true)
	if err != nil || pqSet.keys["pq65"] == nil || pqSet.keys["ec"] != nil {
		t.Errorf("ML-DSA set: %v %v", pqSet, err)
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
