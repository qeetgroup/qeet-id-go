package qeetid

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestExchangeWorkloadTokenForm checks the token exchange a workload sends: no client credentials,
// the trust source as audience, the token as a JWT, and the scope when narrowed.
func TestExchangeWorkloadTokenForm(t *testing.T) {
	f := &fakeAPI{answers: []func(*http.Request) *http.Response{answer(http.StatusOK,
		`{"access_token":"eyJ.principal","token_type":"Bearer","expires_in":300,"expires_at":"2026-12-11T10:05:00Z","scope":"audit.read","issued_token_type":"urn:ietf:params:oauth:token-type:access_token"}`)}}
	c := newFakeClient(t, f)
	tok, err := c.OAuth.ExchangeWorkloadToken(context.Background(), WorkloadTokenParams{TrustSourceID: "ts-1", SubjectToken: "eyJ.workload", Scope: "audit.read"})
	if err != nil {
		t.Fatal(err)
	}
	if tok.AccessToken != "eyJ.principal" || tok.Scope != "audit.read" || tok.IssuedTokenType != TokenTypeAccessToken || !tok.Expiry().Equal(time.Date(2026, 12, 11, 10, 5, 0, 0, time.UTC)) {
		t.Errorf("token %+v", tok)
	}
	got := f.calls()[0]
	form, _ := url.ParseQuery(got.body)
	want := url.Values{"grant_type": {grantTypeTokenExchange}, "subject_token": {"eyJ.workload"}, "subject_token_type": {TokenTypeJWT},
		"audience": {"ts-1"}, "scope": {"audit.read"}}
	if form.Encode() != want.Encode() {
		t.Errorf("form %v, want %v", form, want)
	}
	if auth := got.header.Get("Authorization"); auth != "" {
		t.Errorf("Authorization %q, want none: the workload's token is the credential", auth)
	}
	if _, err := c.OAuth.ExchangeWorkloadToken(context.Background(), WorkloadTokenParams{TrustSourceID: "ts-1"}); err == nil {
		t.Error("an exchange with no token was sent")
	}
}

// TestExchangeWorkloadTokenRefusals checks each refusal reads as an *OAuthError with its code.
func TestExchangeWorkloadTokenRefusals(t *testing.T) {
	for _, code := range []OAuthErrorCode{OAuthInvalidRequest, OAuthInvalidTarget, OAuthInvalidScope, OAuthUnauthorizedClient} {
		f := &fakeAPI{answers: []func(*http.Request) *http.Response{answer(http.StatusBadRequest, fmt.Sprintf(`{"error":%q,"error_description":"refused"}`, code))}}
		_, err := newFakeClient(t, f).OAuth.ExchangeWorkloadToken(context.Background(), WorkloadTokenParams{TrustSourceID: "ts", SubjectToken: "eyJ"})
		var oe *OAuthError
		if !errors.As(err, &oe) || oe.Code != code {
			t.Errorf("%s: %v", code, err)
		}
		if len(f.calls()) != 1 {
			t.Errorf("%s: sent %d requests, want 1 (a refusal isn't retried)", code, len(f.calls()))
		}
	}
}

// TestWorkloadIdentityCredential checks a client authenticating with workload identity: it exchanges
// a fresh identity token, reuses the access token until shortly before it expires, shares one
// exchange between concurrent callers, and sends the access token to the API.
func TestWorkloadIdentityCredential(t *testing.T) {
	var exchanges, identities atomic.Int32
	expiresIn := 600
	f := &fakeAPI{answers: []func(*http.Request) *http.Response{func(r *http.Request) *http.Response {
		if r.URL.Path == grantPath {
			n := exchanges.Add(1)
			return response(http.StatusOK, fmt.Sprintf(`{"access_token":"principal-%d","token_type":"Bearer","expires_in":%d}`, n, expiresIn))
		}
		return response(http.StatusOK, `{"items":[]}`)
	}}}
	identity := IdentityTokenFunc(func(context.Context) (string, error) {
		return fmt.Sprintf("workload-%d", identities.Add(1)), nil
	})
	c := newFakeClient(t, f, withoutAPIKey(), WithWorkloadIdentity("ts-1", identity, "user.read"))

	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := c.ServicePrincipals.List(context.Background(), "org-1"); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if exchanges.Load() != 1 || identities.Load() != 1 {
		t.Errorf("%d exchanges of %d identity tokens, want one shared", exchanges.Load(), identities.Load())
	}
	for _, call := range f.calls() {
		if call.path == grantPath {
			form, _ := url.ParseQuery(call.body)
			if form.Get("subject_token") != "workload-1" || form.Get("audience") != "ts-1" || form.Get("scope") != "user.read" {
				t.Errorf("exchange form %v", form)
			}
			continue
		}
		if auth := call.header.Get("Authorization"); auth != "Bearer principal-1" {
			t.Errorf("API call Authorization %q, want the principal's token", auth)
		}
	}

	src, err := NewWorkloadTokenSource(c, "ts-1", identity)
	if err != nil {
		t.Fatal(err)
	}
	expiresIn = 20
	if tok, _ := src.Token(context.Background()); tok != "principal-2" {
		t.Errorf("standalone source: %q", tok)
	}
	if tok, _ := src.Token(context.Background()); tok != "principal-2" {
		t.Errorf("a 20 s token reused within its last quarter's margin: %q", tok)
	}
	ws := src.(*workloadSource)
	ws.mu.Lock()
	ws.expiry = time.Now().Add(time.Second)
	ws.mu.Unlock()
	if tok, _ := src.Token(context.Background()); tok != "principal-3" || identities.Load() != 3 {
		t.Errorf("near expiry: %q after %d identity tokens, want a fresh exchange", tok, identities.Load())
	}
}

// withoutAPIKey drops the fake client's default API key, so the option under test is the one credential.
func withoutAPIKey() Option {
	return optionFunc(func(c *clientConfig) {
		kept := c.credentials[:0]
		for _, cr := range c.credentials {
			if cr.apiKey == "" {
				kept = append(kept, cr)
			}
		}
		c.credentials = kept
	})
}

// TestWorkloadIdentityFromEnvironment checks the settings the environment supplies, and that a
// client without them fails clearly.
func TestWorkloadIdentityFromEnvironment(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "token")
	if err := os.WriteFile(path, []byte("projected-1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(EnvTrustSourceID, "ts-env")
	t.Setenv(EnvIdentityTokenFile, path)
	t.Setenv(EnvIdentityToken, "")
	cfg, err := workloadSettings("", nil, nil)
	if err != nil || cfg.trustSourceID != "ts-env" {
		t.Fatalf("from the environment: %+v, %v", cfg, err)
	}
	if tok, err := cfg.identity.IdentityToken(context.Background()); err != nil || tok != "projected-1" {
		t.Errorf("the file: %q, %v", tok, err)
	}
	if err := os.WriteFile(path, []byte("projected-2"), 0o600); err != nil {
		t.Fatal(err)
	}
	if tok, _ := cfg.identity.IdentityToken(context.Background()); tok != "projected-2" {
		t.Errorf("the file isn't read again: %q", tok)
	}
	t.Setenv(EnvIdentityTokenFile, "")
	t.Setenv(EnvIdentityToken, "eyJ.env")
	if cfg, _ := workloadSettings("ts-given", nil, nil); cfg.trustSourceID != "ts-given" {
		t.Errorf("a given trust source loses to the environment: %q", cfg.trustSourceID)
	} else if tok, _ := cfg.identity.IdentityToken(context.Background()); tok != "eyJ.env" {
		t.Errorf("the variable: %q", tok)
	}
	t.Setenv(EnvIdentityToken, "")
	if _, err := workloadSettings("ts", nil, nil); err == nil || !strings.Contains(err.Error(), EnvIdentityTokenFile) {
		t.Errorf("no identity source: %v", err)
	}
	t.Setenv(EnvTrustSourceID, "")
	if _, err := NewClient(WithWorkloadIdentity("", IdentityTokenEnv("X"))); err == nil || !strings.Contains(err.Error(), EnvTrustSourceID) {
		t.Errorf("no trust source: %v", err)
	}
	if _, err := IdentityTokenEnv("QEET_ID_UNSET_FOR_TEST").IdentityToken(context.Background()); err == nil {
		t.Error("an unset variable gave a token")
	}
	if _, err := IdentityTokenFile(filepath.Join(dir, "missing")).IdentityToken(context.Background()); err == nil {
		t.Error("a missing file gave a token")
	}
	empty := filepath.Join(dir, "empty")
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := IdentityTokenFile(empty).IdentityToken(context.Background()); err == nil {
		t.Error("an empty file gave a token")
	}
	huge := filepath.Join(dir, "huge")
	if err := os.WriteFile(huge, []byte(strings.Repeat("a", maxIdentityTokenBytes+1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := IdentityTokenFile(huge).IdentityToken(context.Background()); err == nil {
		t.Error("an oversized file gave a token")
	}
}

// TestPlatformIdentityTokens checks the request each platform's token service gets and how its
// answer is read, and that a failing or oversized answer is refused.
func TestPlatformIdentityTokens(t *testing.T) {
	var last *http.Request
	status, body := http.StatusOK, ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		last = r.Clone(context.Background())
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	ctx := context.Background()

	t.Setenv("ACTIONS_ID_TOKEN_REQUEST_URL", srv.URL+"/token?api-version=2.0")
	t.Setenv("ACTIONS_ID_TOKEN_REQUEST_TOKEN", "runner-secret")
	body = `{"count":1,"value":"eyJ.github"}`
	if tok, err := GitHubActionsIdentityToken("https://id.qeet.in").IdentityToken(ctx); err != nil || tok != "eyJ.github" {
		t.Errorf("GitHub Actions: %q, %v", tok, err)
	}
	if last.URL.Query().Get("audience") != "https://id.qeet.in" || last.URL.Query().Get("api-version") != "2.0" || last.Header.Get("Authorization") != "bearer runner-secret" {
		t.Errorf("GitHub Actions request %s %v", last.URL, last.Header)
	}
	t.Setenv("ACTIONS_ID_TOKEN_REQUEST_TOKEN", "")
	if _, err := GitHubActionsIdentityToken("a").IdentityToken(ctx); err == nil || !strings.Contains(err.Error(), "id-token: write") {
		t.Errorf("GitHub Actions without the permission: %v", err)
	}

	body = "eyJ.google\n"
	google := &googleSource{audience: "https://id.qeet.in", base: srv.URL + "/identity", hc: srv.Client()}
	if tok, err := google.IdentityToken(ctx); err != nil || tok != "eyJ.google" {
		t.Errorf("Google: %q, %v", tok, err)
	}
	if last.Header.Get("Metadata-Flavor") != "Google" || last.URL.Query().Get("format") != "full" || last.URL.Query().Get("audience") != "https://id.qeet.in" {
		t.Errorf("Google request %s %v", last.URL, last.Header)
	}

	body = `{"access_token":"eyJ.azure","expires_on":"1796940000"}`
	azure := &azureSource{resource: "api://app", clientID: "mi-client", imds: srv.URL + "/imds", hc: srv.Client()}
	if tok, err := azure.IdentityToken(ctx); err != nil || tok != "eyJ.azure" {
		t.Errorf("Azure IMDS: %q, %v", tok, err)
	}
	if last.Header.Get("Metadata") != "true" || last.URL.Query().Get("api-version") != "2018-02-01" || last.URL.Query().Get("resource") != "api://app" ||
		last.URL.Query().Get("client_id") != "mi-client" {
		t.Errorf("Azure IMDS request %s %v", last.URL, last.Header)
	}
	t.Setenv("IDENTITY_ENDPOINT", srv.URL+"/msi")
	t.Setenv("IDENTITY_HEADER", "app-service-secret")
	if tok, err := azure.IdentityToken(ctx); err != nil || tok != "eyJ.azure" || last.URL.Path != "/msi" ||
		last.Header.Get("X-IDENTITY-HEADER") != "app-service-secret" || last.URL.Query().Get("api-version") != "2019-08-01" {
		t.Errorf("Azure App Service: %q, %v, %s %v", tok, err, last.URL, last.Header)
	}

	for name, answer := range map[string]struct {
		status int
		body   string
	}{
		"a refusal":       {http.StatusForbidden, `{"error":"no identity"}`},
		"no token":        {http.StatusOK, `{"access_token":""}`},
		"an oversized":    {http.StatusOK, `{"access_token":"` + strings.Repeat("a", maxIdentityTokenBytes) + `"}`},
		"not JSON at all": {http.StatusOK, `<html>`},
	} {
		status, body = answer.status, answer.body
		if _, err := azure.IdentityToken(ctx); err == nil {
			t.Errorf("Azure, %s: a token", name)
		} else if strings.Contains(err.Error(), "app-service-secret") {
			t.Errorf("Azure, %s: the error carries the secret header: %v", name, err)
		}
	}
	status = http.StatusOK

	slow := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	defer slow.Close()
	quick, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	if _, err := (&googleSource{audience: "a", base: slow.URL, hc: slow.Client()}).IdentityToken(quick); err == nil {
		t.Error("a metadata server that never answers gave a token")
	}
}
