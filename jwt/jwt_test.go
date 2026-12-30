package jwt

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/asn1"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const (
	testIssuer   = "qeet-id"
	testAudience = "https://api.brightleaffoods.in"
)

// signer holds an ES256 key published under kid, as the server publishes it.
type signer struct {
	kid string
	key *ecdsa.PrivateKey
}

func newSigner(t *testing.T, kid string) *signer {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return &signer{kid: kid, key: k}
}

// jwk is the key as /.well-known/jwks.json publishes it.
func (s *signer) jwk() map[string]string {
	raw, err := s.key.PublicKey.Bytes() // 0x04 || X || Y
	if err != nil {
		panic(err)
	}
	return map[string]string{
		"kty": "EC", "crv": "P-256", "use": "sig", "alg": "ES256", "kid": s.kid,
		"x": base64.RawURLEncoding.EncodeToString(raw[1:33]),
		"y": base64.RawURLEncoding.EncodeToString(raw[33:]),
	}
}

func b64(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// sign builds a compact JWS the way the server's issuer does: ES256 with the
// raw r||s signature and the kid header.
func (s *signer) sign(t *testing.T, header map[string]any, claims map[string]any) string {
	t.Helper()
	if header == nil {
		header = map[string]any{"alg": "ES256", "typ": "JWT", "kid": s.kid}
	}
	input := b64(header) + "." + b64(claims)
	digest := sha256.Sum256([]byte(input))
	der, err := ecdsa.SignASN1(rand.Reader, s.key, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	var rs struct{ R, S *big.Int }
	if _, err := asn1.Unmarshal(der, &rs); err != nil {
		t.Fatal(err)
	}
	sig := make([]byte, 64)
	rs.R.FillBytes(sig[:32])
	rs.S.FillBytes(sig[32:])
	return input + "." + base64.RawURLEncoding.EncodeToString(sig)
}

// accessClaims are the claims of a person's access token as the server issues
// them (platform/crypto/tokens Claims).
func accessClaims(now time.Time) map[string]any {
	return map[string]any{
		"iss": testIssuer, "aud": []string{testAudience}, "sub": "u-1",
		"user_id": "u-1", "organization_id": "t-1", "sid": "s-1", "scope": "openid invoices.read",
		"iat": now.Unix(), "nbf": now.Unix(), "exp": now.Add(10 * time.Minute).Unix(), "jti": "j-1",
		"claims": map[string]any{"plan": "pro"},
	}
}

// jwksServer publishes the signers' keys and counts the fetches.
type jwksServer struct {
	*httptest.Server
	mu      sync.Mutex
	signers []*signer
	fetches atomic.Int32
	down    atomic.Bool
}

func newJWKSServer(t *testing.T, signers ...*signer) *jwksServer {
	t.Helper()
	js := &jwksServer{signers: signers}
	js.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		js.fetches.Add(1)
		if js.down.Load() {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		js.mu.Lock()
		keys := make([]map[string]string, 0, len(js.signers))
		for _, s := range js.signers {
			keys = append(keys, s.jwk())
		}
		js.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": keys})
	}))
	t.Cleanup(js.Close)
	return js
}

func (js *jwksServer) publish(signers ...*signer) {
	js.mu.Lock()
	js.signers = signers
	js.mu.Unlock()
}

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time      { c.mu.Lock(); defer c.mu.Unlock(); return c.now }
func (c *clock) add(d time.Duration) { c.mu.Lock(); c.now = c.now.Add(d); c.mu.Unlock() }

func newTestVerifier(t *testing.T, js *jwksServer, clk *clock, opts ...Option) *Verifier {
	t.Helper()
	base := []Option{WithJWKSURL(js.URL + "/.well-known/jwks.json"), WithClock(clk.Now)}
	v, err := NewVerifier(testIssuer, testAudience, append(base, opts...)...)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestVerifyAccessToken(t *testing.T) {
	s := newSigner(t, "kid-1")
	js := newJWKSServer(t, s)
	clk := &clock{now: time.Now()}
	v := newTestVerifier(t, js, clk)

	c, err := v.Verify(context.Background(), s.sign(t, nil, accessClaims(clk.Now())))
	if err != nil {
		t.Fatal(err)
	}
	if c.UserID != "u-1" || c.OrganizationID != "t-1" || c.SessionID != "s-1" || c.Issuer != testIssuer ||
		!c.HasScope("invoices.read") || c.HasScope("invoices.write") || c.Custom["plan"] != "pro" || c.ID != "j-1" {
		t.Errorf("claims = %+v", c)
	}
	if c.ExpiresAt.Unix() != clk.Now().Add(10*time.Minute).Unix() {
		t.Errorf("ExpiresAt = %v", c.ExpiresAt)
	}
	// The second verification uses the cached keys.
	if _, err := v.Verify(context.Background(), s.sign(t, nil, accessClaims(clk.Now()))); err != nil {
		t.Fatal(err)
	}
	if n := js.fetches.Load(); n != 1 {
		t.Errorf("fetched the JWKS %d times, want 1", n)
	}
}

func TestServiceAndDelegatedTokens(t *testing.T) {
	s := newSigner(t, "kid-1")
	js := newJWKSServer(t, s)
	clk := &clock{now: time.Now()}
	v := newTestVerifier(t, js, clk)

	svc := map[string]any{"iss": testIssuer, "aud": testAudience, "sub": "sp-1", "organization_id": "t-1",
		"scope": "user.read", "actor_type": "service", "exp": clk.Now().Add(time.Minute).Unix()}
	c, err := v.Verify(context.Background(), s.sign(t, nil, svc))
	if err != nil {
		t.Fatal(err)
	}
	if c.ActorType != "service" || c.Subject != "sp-1" || c.UserID != "" || len(c.Audience) != 1 {
		t.Errorf("service claims = %+v", c)
	}

	delegated := accessClaims(clk.Now())
	delegated["act"] = map[string]any{"sub": "agent-7"}
	delegated["exchange_depth"] = 1
	delegated["client_id"] = "app-1"
	c, err = v.Verify(context.Background(), s.sign(t, nil, delegated))
	if err != nil {
		t.Fatal(err)
	}
	if c.Actor == nil || c.Actor.Subject != "agent-7" || c.ExchangeDepth != 1 || c.ClientID != "app-1" {
		t.Errorf("delegated claims = %+v", c)
	}
}

func TestTestOrganizationClaim(t *testing.T) {
	s := newSigner(t, "kid-1")
	js := newJWKSServer(t, s)
	clk := &clock{now: time.Now()}
	v := newTestVerifier(t, js, clk)

	c, err := v.Verify(context.Background(), s.sign(t, nil, accessClaims(clk.Now())))
	if err != nil {
		t.Fatal(err)
	}
	if c.TestOrganization {
		t.Error("a token without the claim is from a test organization")
	}

	test := accessClaims(clk.Now())
	test["test_organization"] = true
	if c, err = v.Verify(context.Background(), s.sign(t, nil, test)); err != nil {
		t.Fatal(err)
	}
	if !c.TestOrganization || c.OrganizationID != "t-1" {
		t.Errorf("claims = %+v", c)
	}

	svc := map[string]any{"iss": testIssuer, "aud": testAudience, "sub": "sp-1", "organization_id": "t-1",
		"actor_type": "service", "test_organization": true, "exp": clk.Now().Add(time.Minute).Unix()}
	if c, err = v.Verify(context.Background(), s.sign(t, nil, svc)); err != nil {
		t.Fatal(err)
	}
	if !c.TestOrganization || c.ActorType != "service" {
		t.Errorf("service claims = %+v", c)
	}
}

// TestDelegationChain checks a person → agent → sub-agent token reads as a chain, first actor first.
func TestDelegationChain(t *testing.T) {
	s := newSigner(t, "kid-1")
	js := newJWKSServer(t, s)
	clk := &clock{now: time.Now()}
	v := newTestVerifier(t, js, clk)

	claims := accessClaims(clk.Now())
	claims["exchange_depth"] = 2
	claims["act"] = map[string]any{"sub": "agent-b", "actor_type": "agent", "agent_id": "agent-b",
		"act": map[string]any{"sub": "agent-a", "actor_type": "agent", "agent_id": "agent-a"}}
	c, err := v.Verify(context.Background(), s.sign(t, nil, claims))
	if err != nil {
		t.Fatal(err)
	}
	chain := c.Chain()
	if !c.Delegated() || len(chain) != 2 || chain[0].Subject != "agent-a" || chain[1].Subject != "agent-b" ||
		chain[1].ActorType != "agent" || chain[0].Act != nil {
		t.Fatalf("chain = %+v", chain)
	}
	if c.Actor.Act == nil || c.Actor.Act.AgentID != "agent-a" {
		t.Errorf("nested act = %+v", c.Actor)
	}
	if !c.ActsFor("agent-a") || !c.ActsFor("agent-b") || c.ActsFor("agent-c") {
		t.Error("ActsFor doesn't match the chain")
	}
	own, err := v.Verify(context.Background(), s.sign(t, nil, accessClaims(clk.Now())))
	if err != nil {
		t.Fatal(err)
	}
	if own.Delegated() || own.Chain() != nil || own.ActsFor("") {
		t.Errorf("a person's own token reads as delegated: %+v", own)
	}
}

func TestVerifyRefusals(t *testing.T) {
	s := newSigner(t, "kid-1")
	other := newSigner(t, "kid-1") // same kid, different key: a forgery
	js := newJWKSServer(t, s)
	clk := &clock{now: time.Now()}
	v := newTestVerifier(t, js, clk)
	now := clk.Now()

	with := func(mut func(map[string]any)) map[string]any {
		c := accessClaims(now)
		mut(c)
		return c
	}
	good := s.sign(t, nil, accessClaims(now))
	parts := strings.Split(good, ".")
	hmacToken := func() string {
		h := b64(map[string]any{"alg": "HS256", "kid": "kid-1"}) + "." + parts[1]
		mac := hmac.New(sha256.New, []byte("public key bytes"))
		mac.Write([]byte(h))
		return h + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	}

	cases := []struct {
		name  string
		token string
		want  error
	}{
		{"expired", s.sign(t, nil, with(func(c map[string]any) { c["exp"] = now.Add(-time.Minute).Unix() })), ErrExpired},
		{"no exp", s.sign(t, nil, with(func(c map[string]any) { delete(c, "exp") })), ErrExpired},
		{"not yet valid", s.sign(t, nil, with(func(c map[string]any) { c["nbf"] = now.Add(time.Minute).Unix() })), ErrNotYetValid},
		{"wrong issuer", s.sign(t, nil, with(func(c map[string]any) { c["iss"] = "https://evil.example" })), ErrIssuerMismatch},
		{"wrong audience", s.sign(t, nil, with(func(c map[string]any) { c["aud"] = "qeet-id" })), ErrAudienceMismatch},
		{"no audience", s.sign(t, nil, with(func(c map[string]any) { delete(c, "aud") })), ErrAudienceMismatch},
		{"alg none", b64(map[string]any{"alg": "none", "kid": "kid-1"}) + "." + parts[1] + ".", ErrUnsupportedAlgorithm},
		{"alg HS256", hmacToken(), ErrUnsupportedAlgorithm},
		{"alg RS256", s.sign(t, map[string]any{"alg": "RS256", "kid": "kid-1"}, accessClaims(now)), ErrUnsupportedAlgorithm},
		{"missing kid", s.sign(t, map[string]any{"alg": "ES256"}, accessClaims(now)), ErrUnknownKey},
		{"critical header", s.sign(t, map[string]any{"alg": "ES256", "kid": "kid-1", "crit": []string{"b64"}}, accessClaims(now)), ErrMalformed},
		{"forged signature", other.sign(t, nil, accessClaims(now)), ErrInvalidSignature},
		{"tampered payload", parts[0] + "." + b64(with(func(c map[string]any) { c["user_id"] = "admin" })) + "." + parts[2], ErrInvalidSignature},
		{"short signature", parts[0] + "." + parts[1] + "." + parts[2][:20], ErrInvalidSignature},
		{"two parts", parts[0] + "." + parts[1], ErrMalformed},
		{"four parts", good + ".x", ErrMalformed},
		{"garbage", "not-a-token", ErrMalformed},
		{"huge", strings.Repeat("a", maxTokenBytes+1), ErrMalformed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := v.Verify(context.Background(), tc.token)
			if !errors.Is(err, tc.want) || !errors.Is(err, ErrInvalidToken) {
				t.Fatalf("Verify = %v, want %v", err, tc.want)
			}
		})
	}
}

// TestOrganizationCheck checks WithOrganizations refuses another organization's tokens, which share the issuer.
func TestOrganizationCheck(t *testing.T) {
	s := newSigner(t, "kid-1")
	js := newJWKSServer(t, s)
	clk := &clock{now: time.Now()}
	ctx := context.Background()
	in := func(organization any) string {
		c := accessClaims(clk.Now())
		c["organization_id"] = organization
		if organization == nil {
			delete(c, "organization_id")
		}
		return s.sign(t, nil, c)
	}
	accepts := func(v *Verifier, organization string) {
		t.Helper()
		if c, err := v.Verify(ctx, in(organization)); err != nil || c.OrganizationID != organization {
			t.Errorf("token of %s: %+v %v", organization, c, err)
		}
	}
	refuses := func(v *Verifier, name, token string) {
		t.Helper()
		if _, err := v.Verify(ctx, token); !errors.Is(err, ErrOrganizationMismatch) || !errors.Is(err, ErrInvalidToken) {
			t.Errorf("%s: %v, want ErrOrganizationMismatch", name, err)
		}
	}

	ours := newTestVerifier(t, js, clk, WithOrganizations("t-1"))
	accepts(ours, "t-1")
	refuses(ours, "another organization", in("t-2"))
	refuses(ours, "no organization", in(nil))
	refuses(ours, "empty organization", in(""))
	svc := map[string]any{"iss": testIssuer, "aud": testAudience, "sub": "sp-9", "organization_id": "t-2",
		"scope": "invoices.read", "actor_type": "service", "exp": clk.Now().Add(time.Minute).Unix()}
	refuses(ours, "another organization's service token", s.sign(t, nil, svc))
	if _, err := ours.Verify(ctx, in([]string{"t-1"})); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("organization as a list: %v, want ErrInvalidToken", err)
	}

	several := newTestVerifier(t, js, clk, WithOrganizations("t-1", "t-2"))
	accepts(several, "t-1")
	accepts(several, "t-2")
	refuses(several, "an organization not listed", in("t-3"))

	replaced := newTestVerifier(t, js, clk, WithOrganizations("t-1"), WithOrganizations("t-2"))
	accepts(replaced, "t-2")
	refuses(replaced, "the replaced organization", in("t-1"))

	// Without WithOrganizations every organization passes.
	accepts(newTestVerifier(t, js, clk), "t-2")

	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/invoices", nil)
	r.Header.Set("Authorization", "Bearer "+in("t-2"))
	ours.Middleware(http.NotFoundHandler()).ServeHTTP(w, r)
	if w.Code != http.StatusUnauthorized || !strings.Contains(w.Header().Get("WWW-Authenticate"), "invalid_token") {
		t.Errorf("middleware, another organization: %d %q", w.Code, w.Header().Get("WWW-Authenticate"))
	}
}

func TestLeeway(t *testing.T) {
	s := newSigner(t, "kid-1")
	js := newJWKSServer(t, s)
	clk := &clock{now: time.Now()}
	v := newTestVerifier(t, js, clk, WithLeeway(time.Minute))
	c := accessClaims(clk.Now())
	c["exp"] = clk.Now().Add(-50 * time.Second).Unix()
	if _, err := v.Verify(context.Background(), s.sign(t, nil, c)); err != nil {
		t.Fatalf("token expired within the leeway refused: %v", err)
	}
	c["exp"] = clk.Now().Add(-70 * time.Second).Unix()
	if _, err := v.Verify(context.Background(), s.sign(t, nil, c)); !errors.Is(err, ErrExpired) {
		t.Fatalf("token expired beyond the leeway: %v", err)
	}
}

func TestKeyRotation(t *testing.T) {
	oldKey, newKey := newSigner(t, "kid-old"), newSigner(t, "kid-new")
	js := newJWKSServer(t, oldKey)
	clk := &clock{now: time.Now()}
	v := newTestVerifier(t, js, clk)
	ctx := context.Background()

	if _, err := v.Verify(ctx, oldKey.sign(t, nil, accessClaims(clk.Now()))); err != nil {
		t.Fatal(err)
	}
	// The server activates a new key and keeps the old one for its grace
	// period. A token naming the new kid makes the verifier fetch again.
	js.publish(newKey, oldKey)
	clk.add(2 * time.Minute)
	if _, err := v.Verify(ctx, newKey.sign(t, nil, accessClaims(clk.Now()))); err != nil {
		t.Fatalf("rotated-in key refused: %v", err)
	}
	if n := js.fetches.Load(); n != 2 {
		t.Fatalf("fetches = %d, want 2", n)
	}
	// Once the old key is retired and the cache expires, its tokens fail.
	js.publish(newKey)
	clk.add(DefaultKeyCacheTTL)
	if _, err := v.Verify(ctx, oldKey.sign(t, nil, accessClaims(clk.Now()))); !errors.Is(err, ErrUnknownKey) {
		t.Fatalf("retired key: %v, want ErrUnknownKey", err)
	}
}

func TestUnknownKidCannotHammerTheJWKS(t *testing.T) {
	s, stranger := newSigner(t, "kid-1"), newSigner(t, "kid-random")
	js := newJWKSServer(t, s)
	clk := &clock{now: time.Now()}
	v := newTestVerifier(t, js, clk)
	ctx := context.Background()
	if _, err := v.Verify(ctx, s.sign(t, nil, accessClaims(clk.Now()))); err != nil {
		t.Fatal(err)
	}
	for range 50 {
		if _, err := v.Verify(ctx, stranger.sign(t, nil, accessClaims(clk.Now()))); !errors.Is(err, ErrUnknownKey) {
			t.Fatalf("err = %v", err)
		}
	}
	if n := js.fetches.Load(); n > 2 {
		t.Fatalf("50 unknown kids caused %d fetches, want at most 2", n)
	}
}

func TestKeysUnavailable(t *testing.T) {
	s := newSigner(t, "kid-1")
	js := newJWKSServer(t, s)
	clk := &clock{now: time.Now()}
	v := newTestVerifier(t, js, clk)
	ctx := context.Background()

	js.down.Store(true)
	_, err := v.Verify(ctx, s.sign(t, nil, accessClaims(clk.Now())))
	if !errors.Is(err, ErrKeysUnavailable) || errors.Is(err, ErrInvalidToken) {
		t.Fatalf("err = %v, want ErrKeysUnavailable only", err)
	}

	// Once keys are cached, an outage at refresh time serves the stale keys.
	js.down.Store(false)
	clk.add(2 * time.Minute)
	if _, err := v.Verify(ctx, s.sign(t, nil, accessClaims(clk.Now()))); err != nil {
		t.Fatal(err)
	}
	js.down.Store(true)
	clk.add(DefaultKeyCacheTTL + time.Minute)
	if _, err := v.Verify(ctx, s.sign(t, nil, accessClaims(clk.Now()))); err != nil {
		t.Fatalf("stale keys not used during an outage: %v", err)
	}
}

func TestConcurrentFirstUseFetchesOnce(t *testing.T) {
	s := newSigner(t, "kid-1")
	js := newJWKSServer(t, s)
	clk := &clock{now: time.Now()}
	v := newTestVerifier(t, js, clk)
	token := s.sign(t, nil, accessClaims(clk.Now()))
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if _, err := v.Verify(context.Background(), token); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if n := js.fetches.Load(); n != 1 {
		t.Fatalf("fetches = %d, want 1", n)
	}
}

func TestNewVerifierChecks(t *testing.T) {
	if _, err := NewVerifier("", testAudience); err == nil {
		t.Error("empty issuer accepted")
	}
	if _, err := NewVerifier(testIssuer, ""); err == nil {
		t.Error("empty audience accepted")
	}
	if _, err := NewVerifier(testIssuer, testAudience, WithJWKSURL("http://keys.example.com/jwks.json")); err == nil {
		t.Error("plain http JWKS URL accepted")
	}
	if _, err := NewVerifier(testIssuer, testAudience); err != nil {
		t.Errorf("defaults refused: %v", err)
	}
	for name, opt := range map[string]Option{
		"no organization":    WithOrganizations(),
		"empty organization": WithOrganizations(""),
		"one of them empty":  WithOrganizations("t-1", ""),
	} {
		if _, err := NewVerifier(testIssuer, testAudience, WithOrganizations("t-1"), opt); err == nil {
			t.Errorf("WithOrganizations, %s: accepted", name)
		}
	}
}

func TestJWKRejectsOtherKeys(t *testing.T) {
	s := newSigner(t, "k")
	j := s.jwk()
	for _, mut := range []func(map[string]string){
		func(m map[string]string) { m["crv"] = "P-384" },
		func(m map[string]string) { m["kty"] = "RSA" },
		func(m map[string]string) { m["alg"] = "ES384" },
		func(m map[string]string) { m["use"] = "enc" },
		func(m map[string]string) { m["x"] = "!!" },
	} {
		m := map[string]string{}
		for k, v := range j {
			m[k] = v
		}
		mut(m)
		k := jwk{Kty: m["kty"], Crv: m["crv"], X: m["x"], Y: m["y"], Kid: m["kid"], Use: m["use"], Alg: m["alg"]}
		if _, err := k.publicKey(); err == nil {
			t.Errorf("accepted %v", m)
		}
	}
}

func TestMiddleware(t *testing.T) {
	s := newSigner(t, "kid-1")
	js := newJWKSServer(t, s)
	clk := &clock{now: time.Now()}
	v := newTestVerifier(t, js, clk)
	h := v.Middleware(RequireScope("invoices.read")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, _ := ClaimsFromContext(r.Context())
		_, _ = w.Write([]byte(c.UserID))
	})))
	call := func(auth string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "/invoices", nil)
		if auth != "" {
			r.Header.Set("Authorization", auth)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}

	if w := call("Bearer " + s.sign(t, nil, accessClaims(clk.Now()))); w.Code != http.StatusOK || w.Body.String() != "u-1" {
		t.Errorf("valid: %d %q", w.Code, w.Body.String())
	}
	if w := call("bearer " + s.sign(t, nil, accessClaims(clk.Now()))); w.Code != http.StatusOK {
		t.Errorf("lower-case scheme: %d", w.Code)
	}
	if w := call(""); w.Code != http.StatusUnauthorized || w.Header().Get("WWW-Authenticate") != "Bearer" {
		t.Errorf("missing: %d %q", w.Code, w.Header().Get("WWW-Authenticate"))
	}
	if w := call("Basic dXNlcjpwYXNz"); w.Code != http.StatusUnauthorized {
		t.Errorf("basic: %d", w.Code)
	}
	if w := call("Bearer garbage"); w.Code != http.StatusUnauthorized || !strings.Contains(w.Header().Get("WWW-Authenticate"), "invalid_token") {
		t.Errorf("invalid: %d %q", w.Code, w.Header().Get("WWW-Authenticate"))
	}
	noScope := accessClaims(clk.Now())
	noScope["scope"] = "openid"
	if w := call("Bearer " + s.sign(t, nil, noScope)); w.Code != http.StatusForbidden || !strings.Contains(w.Header().Get("WWW-Authenticate"), "insufficient_scope") {
		t.Errorf("insufficient scope: %d %q", w.Code, w.Header().Get("WWW-Authenticate"))
	}
	js.down.Store(true)
	fresh := newTestVerifier(t, js, clk)
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("Authorization", "Bearer "+s.sign(t, nil, accessClaims(clk.Now())))
	fresh.Middleware(http.NotFoundHandler()).ServeHTTP(w, r)
	if w.Code != http.StatusServiceUnavailable {
		t.Errorf("keys down: %d, want 503", w.Code)
	}
}

// issuerServer is a fake Qeet ID: discovery, jwks.json with the EC keys and,
// with post-quantum on, jwks-pq.json with every key and pq_jwks_uri.
type issuerServer struct {
	*httptest.Server
	mu           sync.Mutex
	keys         []map[string]string
	pqOn         bool
	issuer       string // the discovery document's issuer; default the server's URL
	pqURL        string // the discovery document's pq_jwks_uri; default the server's
	cacheControl string // the key sets' Cache-Control
	redirects    map[string]string
	down         map[string]bool
	fetches      map[string]int
}

const (
	pathDiscovery = "/.well-known/openid-configuration"
	pathJWKS      = "/.well-known/jwks.json"
	pathPQJWKS    = "/.well-known/jwks-pq.json"
)

func newIssuerServer(t *testing.T, pqOn bool, keys ...map[string]string) *issuerServer {
	t.Helper()
	is := &issuerServer{keys: keys, pqOn: pqOn, cacheControl: "max-age=3600", redirects: map[string]string{}, down: map[string]bool{}, fetches: map[string]int{}}
	is.Server = httptest.NewServer(http.HandlerFunc(is.serve))
	t.Cleanup(is.Close)
	return is
}

func (is *issuerServer) serve(w http.ResponseWriter, r *http.Request) {
	is.mu.Lock()
	defer is.mu.Unlock()
	is.fetches[r.URL.Path]++
	if is.down[r.URL.Path] {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	if to, ok := is.redirects[r.URL.Path]; ok {
		http.Redirect(w, r, to, http.StatusFound)
		return
	}
	var body any
	switch r.URL.Path {
	case pathDiscovery:
		doc := map[string]any{"issuer": is.URL, "jwks_uri": is.URL + pathJWKS}
		if is.issuer != "" {
			doc["issuer"] = is.issuer
		}
		if is.pqOn {
			doc["pq_jwks_uri"] = is.URL + pathPQJWKS
			if is.pqURL != "" {
				doc["pq_jwks_uri"] = is.pqURL
			}
		}
		body = doc
	case pathJWKS:
		keys := []map[string]string{}
		for _, k := range is.keys {
			if k["kty"] != "AKP" {
				keys = append(keys, k)
			}
		}
		body = map[string]any{"keys": keys}
	case pathPQJWKS:
		if !is.pqOn {
			http.NotFound(w, r)
			return
		}
		body = map[string]any{"keys": is.keys}
	default:
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if r.URL.Path != pathDiscovery && is.cacheControl != "" {
		w.Header().Set("Cache-Control", is.cacheControl)
	}
	_ = json.NewEncoder(w).Encode(body)
}

func (is *issuerServer) publish(keys ...map[string]string) {
	is.mu.Lock()
	is.keys = keys
	is.mu.Unlock()
}

func (is *issuerServer) setPQ(on bool) {
	is.mu.Lock()
	is.pqOn = on
	is.mu.Unlock()
}

func (is *issuerServer) setDown(path string, down bool) {
	is.mu.Lock()
	is.down[path] = down
	is.mu.Unlock()
}

func (is *issuerServer) fetched(path string) int {
	is.mu.Lock()
	defer is.mu.Unlock()
	return is.fetches[path]
}

// issuerClaims are accessClaims issued by the fake issuer.
func (is *issuerServer) claims(now time.Time) map[string]any {
	c := accessClaims(now)
	c["iss"] = is.URL
	return c
}

func newPQTestVerifier(t *testing.T, is *issuerServer, clk *clock, opts ...Option) *Verifier {
	t.Helper()
	base := []Option{WithPostQuantum(), WithClock(clk.Now)}
	v, err := NewVerifier(is.URL, testAudience, append(base, opts...)...)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestPostQuantumReadsTheIssuersDiscovery(t *testing.T) {
	v, err := NewVerifier("https://api.id.qeet.in/", testAudience, WithPostQuantum())
	if err != nil {
		t.Fatal(err)
	}
	if v.keys.discoveryURL != "https://api.id.qeet.in/.well-known/openid-configuration" || v.keys.jwksURL != "" {
		t.Errorf("discovery %q, jwks %q", v.keys.discoveryURL, v.keys.jwksURL)
	}
	plain, err := NewVerifier(testIssuer, testAudience)
	if err != nil {
		t.Fatal(err)
	}
	if plain.keys.discoveryURL != "" || plain.keys.jwksURL != DefaultJWKSURL {
		t.Errorf("without post-quantum: discovery %q, jwks %q", plain.keys.discoveryURL, plain.keys.jwksURL)
	}
	for _, issuer := range []string{testIssuer, "http://id.example.com", "ftp://id.example.com"} {
		if _, err := NewVerifier(issuer, testAudience, WithPostQuantum()); err == nil {
			t.Errorf("issuer %q accepted with WithPostQuantum", issuer)
		}
	}
}

func TestPostQuantumOffVerifiesES256Alone(t *testing.T) {
	s := newSigner(t, "ec")
	is := newIssuerServer(t, false, s.jwk())
	clk := &clock{now: time.Now()}
	v := newPQTestVerifier(t, is, clk)
	for range 3 {
		if _, err := v.Verify(context.Background(), s.sign(t, nil, is.claims(clk.Now()))); err != nil {
			t.Fatal(err)
		}
	}
	if d, j, pq := is.fetched(pathDiscovery), is.fetched(pathJWKS), is.fetched(pathPQJWKS); d != 1 || j != 1 || pq != 0 {
		t.Errorf("fetches: discovery %d, jwks %d, jwks-pq %d; want 1, 1, 0", d, j, pq)
	}
}

func TestPostQuantumWithJWKSURL(t *testing.T) {
	s := newSigner(t, "ec")
	is := newIssuerServer(t, false, s.jwk())
	js := newJWKSServer(t, s)
	clk := &clock{now: time.Now()}
	v := newPQTestVerifier(t, is, clk, WithJWKSURL(js.URL+pathJWKS))
	if _, err := v.Verify(context.Background(), s.sign(t, nil, is.claims(clk.Now()))); err != nil {
		t.Fatal(err)
	}
	if is.fetched(pathJWKS) != 0 || js.fetches.Load() != 1 || is.fetched(pathDiscovery) != 1 {
		t.Errorf("read jwks_uri %d times and WithJWKSURL %d times", is.fetched(pathJWKS), js.fetches.Load())
	}
}

func TestDiscoveryMustNameTheIssuer(t *testing.T) {
	s := newSigner(t, "ec")
	is := newIssuerServer(t, true, s.jwk())
	is.issuer = "https://evil.example"
	clk := &clock{now: time.Now()}
	v := newPQTestVerifier(t, is, clk)
	_, err := v.Verify(context.Background(), s.sign(t, nil, is.claims(clk.Now())))
	if !errors.Is(err, ErrKeysUnavailable) || errors.Is(err, ErrInvalidToken) {
		t.Fatalf("err = %v, want ErrKeysUnavailable", err)
	}
	if is.fetched(pathJWKS) != 0 || is.fetched(pathPQJWKS) != 0 {
		t.Error("read a key set named by another issuer's discovery document")
	}
}

func TestDiscoveryKeySetsMustUseHTTPS(t *testing.T) {
	s := newSigner(t, "ec")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"issuer": "http://" + r.Host, "jwks_uri": "http://keys.example.com/jwks.json"})
	}))
	t.Cleanup(srv.Close)
	clk := &clock{now: time.Now()}
	v, err := NewVerifier(srv.URL, testAudience, WithPostQuantum(), WithClock(clk.Now))
	if err != nil {
		t.Fatal(err)
	}
	c := accessClaims(clk.Now())
	c["iss"] = srv.URL
	if _, err := v.Verify(context.Background(), s.sign(t, nil, c)); !errors.Is(err, ErrKeysUnavailable) {
		t.Fatalf("err = %v, want ErrKeysUnavailable", err)
	}
}

func TestKeyCacheWindow(t *testing.T) {
	s := newSigner(t, "kid-1")
	js := newJWKSServer(t, s) // sends no Cache-Control
	clk := &clock{now: time.Now()}
	ctx := context.Background()
	v := newTestVerifier(t, js, clk)
	verify := func() error { _, err := v.Verify(ctx, s.sign(t, nil, accessClaims(clk.Now()))); return err }
	if err := verify(); err != nil {
		t.Fatal(err)
	}
	clk.add(DefaultKeyCacheTTL - time.Second)
	if err := verify(); err != nil || js.fetches.Load() != 1 {
		t.Fatalf("within the TTL: %v, %d fetches, want 1", err, js.fetches.Load())
	}
	clk.add(time.Second)
	if err := verify(); err != nil || js.fetches.Load() != 2 {
		t.Fatalf("at the TTL: %v, %d fetches, want 2", err, js.fetches.Load())
	}

	// Through an outage the cached keys serve until an hour after the last fetch.
	js.down.Store(true)
	clk.add(MaxKeyCacheTTL - time.Second)
	if err := verify(); err != nil {
		t.Fatalf("stale keys within the hour: %v", err)
	}
	clk.add(time.Minute)
	if err := verify(); !errors.Is(err, ErrKeysUnavailable) {
		t.Fatalf("keys past the hour: %v, want ErrKeysUnavailable", err)
	}
	js.down.Store(false)
	clk.add(DefaultMinRefreshInterval)
	if err := verify(); err != nil {
		t.Fatalf("after the outage: %v", err)
	}
}

func TestCacheTTLFollowsMaxAge(t *testing.T) {
	for _, c := range []struct {
		cacheControl string
		limit        time.Duration
		want         time.Duration
	}{
		{"", 0, DefaultKeyCacheTTL},
		{"max-age=3600", 0, time.Hour},
		{"public, max-age=120", 0, 2 * time.Minute},
		{"MAX-AGE=0", 0, MinKeyCacheTTL},
		{"max-age=5", 0, MinKeyCacheTTL},
		{"no-store", 0, MinKeyCacheTTL},
		{"no-cache, max-age=600", 0, MinKeyCacheTTL},
		{"max-age=600, no-store", 0, MinKeyCacheTTL},
		{"max-age=86400", 0, MaxKeyCacheTTL},
		{"max-age=99999999999999999999", 0, DefaultKeyCacheTTL},
		{"max-age=-5", 0, DefaultKeyCacheTTL},
		{"max-age=3600", 10 * time.Minute, 10 * time.Minute},
		{"max-age=60", 10 * time.Minute, time.Minute},
		{"", 10 * time.Minute, 10 * time.Minute},
		{"", time.Second, MinKeyCacheTTL},
	} {
		h := http.Header{}
		if c.cacheControl != "" {
			h.Set("Cache-Control", c.cacheControl)
		}
		k := &keySet{ttlLimit: c.limit}
		if got := k.cacheTTL(h); got != c.want {
			t.Errorf("%q with limit %v: %v, want %v", c.cacheControl, c.limit, got, c.want)
		}
	}
	if v, _ := NewVerifier(testIssuer, testAudience, WithKeyCacheTTL(24*time.Hour)); v.keys.ttlLimit != MaxKeyCacheTTL {
		t.Errorf("WithKeyCacheTTL(24h) kept %v, want %v", v.keys.ttlLimit, MaxKeyCacheTTL)
	}
}

func TestKeySetsAreCachedForTheirMaxAge(t *testing.T) {
	s := newSigner(t, "ec")
	is := newIssuerServer(t, false, s.jwk())
	is.cacheControl = "max-age=120"
	clk := &clock{now: time.Now()}
	v := newPQTestVerifier(t, is, clk)
	verify := func() error {
		_, err := v.Verify(context.Background(), s.sign(t, nil, is.claims(clk.Now())))
		return err
	}
	if err := verify(); err != nil {
		t.Fatal(err)
	}
	clk.add(2*time.Minute - time.Second)
	if err := verify(); err != nil || is.fetched(pathJWKS) != 1 {
		t.Fatalf("within max-age: %v, %d fetches, want 1", err, is.fetched(pathJWKS))
	}
	clk.add(time.Second)
	if err := verify(); err != nil || is.fetched(pathJWKS) != 2 || is.fetched(pathDiscovery) != 2 {
		t.Fatalf("at max-age: %v, %d fetches, want 2", err, is.fetched(pathJWKS))
	}
}

func TestNoStoreStillCachesThirtySeconds(t *testing.T) {
	s := newSigner(t, "ec")
	is := newIssuerServer(t, false, s.jwk())
	is.cacheControl = "no-store, max-age=0"
	clk := &clock{now: time.Now()}
	v := newPQTestVerifier(t, is, clk)
	for range 20 {
		if _, err := v.Verify(context.Background(), s.sign(t, nil, is.claims(clk.Now()))); err != nil {
			t.Fatal(err)
		}
		clk.add(time.Second)
	}
	if n := is.fetched(pathJWKS); n != 1 {
		t.Fatalf("20 tokens in 20 s fetched the keys %d times, want 1", n)
	}
	clk.add(MinKeyCacheTTL)
	if _, err := v.Verify(context.Background(), s.sign(t, nil, is.claims(clk.Now()))); err != nil || is.fetched(pathJWKS) != 2 {
		t.Fatalf("after 30 s: %v, %d fetches, want 2", err, is.fetched(pathJWKS))
	}
}

func TestScheduledKeyRotation(t *testing.T) {
	a, b, c, stranger := newSigner(t, "kid-a"), newSigner(t, "kid-b"), newSigner(t, "kid-c"), newSigner(t, "kid-x")
	js := newJWKSServer(t, a)
	clk := &clock{now: time.Now()}
	v := newTestVerifier(t, js, clk)
	ctx := context.Background()
	verify := func(s *signer) error { _, err := v.Verify(ctx, s.sign(t, nil, accessClaims(clk.Now()))); return err }
	if err := verify(a); err != nil {
		t.Fatal(err)
	}

	// The next key is published days before it signs; a routine refresh picks it up.
	js.publish(a, b)
	clk.add(DefaultKeyCacheTTL)
	if err := verify(a); err != nil || js.fetches.Load() != 2 {
		t.Fatalf("routine refresh: %v, %d fetches, want 2", err, js.fetches.Load())
	}
	clk.add(time.Minute)
	if err := verify(b); err != nil || js.fetches.Load() != 2 {
		t.Fatalf("first token of the next key: %v, %d fetches, want 2", err, js.fetches.Load())
	}
	if err := verify(a); err != nil {
		t.Fatalf("the old key, still published: %v", err)
	}

	// An unknown kid refreshes at most every 30 s.
	clk.add(DefaultMinRefreshInterval)
	for range 3 {
		if err := verify(stranger); !errors.Is(err, ErrUnknownKey) {
			t.Fatalf("unknown kid: %v", err)
		}
		clk.add(DefaultMinRefreshInterval / 3)
	}
	if n := js.fetches.Load(); n != 3 {
		t.Fatalf("unknown kids within 30 s: %d fetches, want 3", n)
	}
	_ = verify(stranger) // 30 s after the last fetch
	if n := js.fetches.Load(); n != 4 {
		t.Fatalf("unknown kid at 30 s: %d fetches, want 4", n)
	}

	// Emergency: the server withdraws the key and signs with a new one at once.
	js.publish(c)
	clk.add(DefaultMinRefreshInterval)
	if err := verify(c); err != nil {
		t.Fatalf("replacement key: %v", err)
	}
	for name, s := range map[string]*signer{"withdrawn": b, "retired": a} {
		if err := verify(s); !errors.Is(err, ErrUnknownKey) {
			t.Errorf("%s key after the refresh: %v, want ErrUnknownKey", name, err)
		}
	}
}

func TestKeySetRedirectsStayOnHTTPS(t *testing.T) {
	s := newSigner(t, "ec")
	is := newIssuerServer(t, false, s.jwk())
	is.redirects[pathJWKS] = "http://keys.example.com/jwks.json"
	clk := &clock{now: time.Now()}
	v := newPQTestVerifier(t, is, clk)
	if _, err := v.Verify(context.Background(), s.sign(t, nil, is.claims(clk.Now()))); !errors.Is(err, ErrKeysUnavailable) {
		t.Fatalf("jwks_uri redirected to plain http: %v, want ErrKeysUnavailable", err)
	}

	// A caller's own redirect policy still applies after the verifier's.
	js := newJWKSServer(t, s)
	is.redirects[pathJWKS] = js.URL + pathJWKS
	called := false
	hc := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { called = true; return nil }}
	v = newPQTestVerifier(t, is, clk, WithHTTPClient(hc))
	if _, err := v.Verify(context.Background(), s.sign(t, nil, is.claims(clk.Now()))); err != nil || !called {
		t.Fatalf("redirect within https/loopback: %v, caller's policy called %v", err, called)
	}
}
