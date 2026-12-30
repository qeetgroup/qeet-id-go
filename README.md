<div align="center">

# 🔐 Qeet ID for Go

**The Go SDK for Qeet ID: manage organizations, people, access and federation from your servers, receive webhooks safely, and verify access tokens in your own APIs.**

[![Go](https://img.shields.io/badge/Go-1.26%20%7C%201.27-00ADD8?logo=go&logoColor=white)](#-quick-start)
[![context.Context](https://img.shields.io/badge/context-aware-00ADD8)](#-quick-start)
[![Errors](https://img.shields.io/badge/errors-typed-7C3AED)](#-errors)
[![Pagination](https://img.shields.io/badge/pagination-iter.Seq2-0EA5E9)](#-pagination)
[![Dependencies](https://img.shields.io/badge/dependencies-standard%20library%20only-16A34A)](go.mod)
[![Tests](https://img.shields.io/badge/tests-passing-16A34A)](#-building)

[📖 Docs](https://docs.qeet.in) · [🚀 Quick start](#-quick-start) · [🧩 API](https://apis.qeet.in) · [📝 Changelog](CHANGELOG.md)

</div>

## 📦 What's inside

| | |
|:--|:--|
| 🧭 **49 services** | One client with a service per area of the API — `client.Users`, `client.Roles`, `client.Webhooks`, `client.SAMLConnections` and more — about 330 operations in all |
| 🔐 **Three ways to authenticate** | An API key, a service principal with client credentials (tokens cached and renewed for you), or any bearer token source |
| 🚨 **Typed errors** | `*APIError` with the server's code, message and request ID, `*OAuthError` for token endpoints, and sentinels for `errors.Is` |
| 🔁 **Safe retries** | Exponential backoff with jitter, `Retry-After`, idempotency keys; never a retry that could apply a write twice |
| 📄 **Pagination** | `Page[T]` for one page, `All` iterators (`iter.Seq2`) for every item, `Truncated` on capped lists |
| 🪝 **Webhooks** | Package `webhook`: constant-time signature checks, replay protection, secret rotation, typed events, a `net/http` handler |
| 🔑 **Token verification** | Package `jwt`: ES256 access tokens checked locally against the published keys, with an organization check and middleware; ML-DSA-65/87 (post-quantum) with `jwt.WithPostQuantum()` |
| 🤝 **OAuth** | Client credentials, code exchange, refresh, token exchange, device and backchannel flows, introspection, revocation |
| 🪶 **No dependencies** | The Go standard library only |

## 🚀 Quick start

**Requirements:** Go 1.26 or 1.27 — the SDK supports the two most recent Go releases, following the Go team's
[release policy](https://go.dev/doc/devel/release#policy) — and a server-side credential for your Qeet ID organization: an
API key, or a service principal's or AI agent's ID and secret.

**Install:**

```bash
go get github.com/qeetgroup/qeet-id-go
```

The package name is `qeetid`; `goimports` writes the import as `qeetid "github.com/qeetgroup/qeet-id-go"`.

**Use.** Create one client and share it — it is safe for concurrent use:

```go
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"

	qeetid "github.com/qeetgroup/qeet-id-go"
)

func main() {
	client, err := qeetid.NewClient(qeetid.WithAPIKey(os.Getenv("QEETID_API_KEY")))
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()

	user, err := client.Users.Create(ctx, qeetid.CreateUserParams{
		OrganizationID: os.Getenv("QEETID_ORGANIZATION_ID"),
		Email:          "ada@brightleaffoods.in",
		DisplayName:    "Ada Lovelace",
	})
	if errors.Is(err, qeetid.ErrConflict) {
		log.Fatal("a user with this email already exists")
	}
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println("created", user.ID)
}
```

Every method takes a `context.Context` first, then the path parameters in the order the API path names them, then a
parameter struct when the call has one, and optional `RequestOption` values last. It returns an `error` last.

> [!WARNING]
> API keys and client secrets belong on servers. Never ship one to a browser or a mobile app.

## ⚙️ Options

```go
client, err := qeetid.NewClient(
	qeetid.WithAPIKey(os.Getenv("QEETID_API_KEY")),
	qeetid.WithTimeout(10*time.Second),
	qeetid.WithMaxRetries(3),
	qeetid.WithLogger(slog.Default()),
	qeetid.WithUserAgentSuffix("billing-worker/2.3.0"),
)
```

| Option | Default | What it does |
|:--|:--|:--|
| `WithAPIKey(key)` | — | Sends `Authorization: ApiKey <key>` |
| `WithClientCredentials(id, secret, scopes...)` | — | Fetches, caches and renews service principal or AI agent tokens |
| `WithWorkloadIdentity(trustSourceID, identity, scopes...)` | — | Swaps the workload's own token (GitHub Actions, GitLab CI, Kubernetes, AWS, Google Cloud, Azure) for a service principal's, caches and renews it |
| `WithTokenSource(ts)` | — | Sends `Authorization: Bearer <token>` from your own source |
| `WithBaseURL(url)` | `https://api.id.qeet.in` | https only; http is allowed for a loopback host such as a local development server |
| `WithHTTPClient(c)` | a new `http.Client` | Your own transport, proxy or TLS settings |
| `WithTimeout(d)` | 30 s | Bounds each attempt; the context bounds the whole call |
| `WithMaxRetries(n)` | 2 | `0` turns retries off |
| `WithRetryDelay(min, max)` | 500 ms, 8 s | Bounds of the backoff between retries |
| `WithLogger(l)` | no logging | A `*slog.Logger`: each attempt at debug, each retry at warn — never credentials, headers or bodies |
| `WithUserAgentSuffix(s)` | — | Appended to `qeet-id-go/<version> (<go version>; <os>/<arch>)` |
| `WithHeader(k, v)` | — | An extra header on every request; the client's own headers cannot be overridden |

Use exactly one credential option. A client without one can still call the public endpoints — `client.OAuth`,
`client.Credentials.Verify`, `client.LDAP.Authenticate` — and returns `qeetid.ErrNoCredentials` for anything else,
without sending the request.

## 🔐 Authentication

| Credential | Use it when | Option |
|:--|:--|:--|
| 🗝️ **API key** | A backend calls the management API | `WithAPIKey` |
| 🤖 **Service principal or AI agent** | You want short-lived tokens instead of a long-lived key | `WithClientCredentials` |
| ☁️ **Workload identity** | A CI job, pod or cloud workload should hold no secret at all | `WithWorkloadIdentity` |
| 🎫 **Token source** | You already hold a token, such as a person's | `WithTokenSource` |

```go
// Service principal: one token shared across goroutines, renewed a minute before it expires.
client, err := qeetid.NewClient(qeetid.WithClientCredentials(
	os.Getenv("QEETID_CLIENT_ID"), os.Getenv("QEETID_CLIENT_SECRET"),
))
```

An AI agent authenticates the same way, with its ID as the client ID and its secret as the client secret: both come
from the one token endpoint, `POST /v1/oauth/token`, with `grant_type=client_credentials`.

### Workload identity federation

A workload swaps its own token for a service principal's: the organization trusts the platform's issuer (a workload
trust source) and a rule maps the workload's claims to the principal. No secret is stored anywhere. The client asks
the identity source for a fresh token at each exchange (a trust source may take each token once) and caches the
access token until shortly before it expires.

```go
// GitHub Actions (the job needs permissions: id-token: write).
client, err := qeetid.NewClient(qeetid.WithWorkloadIdentity(trustSourceID,
	qeetid.GitHubActionsIdentityToken("https://id.qeet.in")))

// GitLab CI: id_tokens: { QEET_ID_TOKEN: { aud: https://id.qeet.in } }
qeetid.WithWorkloadIdentity(trustSourceID, qeetid.IdentityTokenEnv("QEET_ID_TOKEN"))

// Kubernetes: a projected service account token, read again at every exchange.
qeetid.WithWorkloadIdentity(trustSourceID, qeetid.IdentityTokenFile("/var/run/secrets/qeet-id/token"))

// Google Cloud (Compute Engine, GKE, Cloud Run): the metadata server's identity token.
qeetid.WithWorkloadIdentity(trustSourceID, qeetid.GoogleIdentityToken("https://id.qeet.in"))

// Azure managed identity: an Entra token for the audience app registration ("" = system-assigned).
qeetid.WithWorkloadIdentity(trustSourceID, qeetid.AzureManagedIdentityToken("api://"+appID, ""))

// AWS (IAM outbound identity federation): your own function calling sts:GetWebIdentityToken.
qeetid.WithWorkloadIdentity(trustSourceID, qeetid.IdentityTokenFunc(func(ctx context.Context) (string, error) {
	out, err := stsClient.GetWebIdentityToken(ctx, &sts.GetWebIdentityTokenInput{ /* Audience, SigningAlgorithm: "ES384" */ })
	if err != nil {
		return "", err
	}
	return *out.WebIdentityToken, nil
}))

// Everything from the environment: QEET_ID_TRUST_SOURCE_ID, and QEET_ID_IDENTITY_TOKEN_FILE or QEET_ID_IDENTITY_TOKEN.
qeetid.WithWorkloadIdentity("", nil)
```

Arguments win over the environment. `NewWorkloadTokenSource` gives the access token itself, and
`client.OAuth.ExchangeWorkloadToken` runs one exchange. A refusal is an `*OAuthError`: `invalid_target` for an unknown
or disabled trust source, `invalid_request` for a token it doesn't accept (the same answer whatever failed; the
organization's audit log records why, and `client.WorkloadIdentity.TestTrustSource` explains a token),
`invalid_scope`, or `unauthorized_client` for a disabled service principal. `client.WorkloadIdentity` manages trust
sources and their rules.

A [`golang.org/x/oauth2`](https://pkg.go.dev/golang.org/x/oauth2) token source fits in a few lines, so the SDK does not
depend on that module — `clientcredentials.Config` works against Qeet ID unchanged with `TokenURL` set to
`https://api.id.qeet.in/v1/oauth/token`:

```go
qeetid.WithTokenSource(qeetid.TokenSourceFunc(func(context.Context) (string, error) {
	t, err := ts.Token() // ts is an oauth2.TokenSource
	if err != nil {
		return "", err
	}
	return t.AccessToken, nil
}))
```

## 🧭 Services

| Area | Services |
|:--|:--|
| 👥 **Organizations and people** | `Organizations` · `Users` · `Groups` · `Invitations` · `Domains` · `Branding` |
| 🛡️ **Access control** | `Roles` · `Permissions` · `ABACPolicies` · `Relationships` · `AuthZEN` |
| 🔏 **Sign-in and security** | `AuthPolicy` · `SecurityPolicy` · `IPRules` · `Threats` |
| 🌐 **Applications and federation** | `OAuth` · `OIDCClients` · `OAuthResources` · `OAuthGrants` · `OAuthDelegation` · `DeviceAuthorizations` · `SigningKeys` · `ServicePrincipals` · `WorkloadIdentity` · `SocialProviders` · `SAMLConnections` · `SAMLServiceProviders` · `OIDCConnections` · `LDAP` · `Directory` · `SCIM` · `AdminPortalLinks` |
| 🛠️ **Developer** | `APIKeys` · `Agents` · `Credentials` · `AuthHooks` · `Webhooks` · `Secrets` · `TokenVault` |
| 📊 **Operations** | `Audit` · `Analytics` · `Compliance` · `Retention` · `EncryptionKeys` · `GDPR` · `LogSinks` · `RateLimits` · `EmailTemplates` · `EmailDelivery` · `Billing` · `Entitlements` |

Each method's documentation names the endpoint it calls. A few of them:

```go
// Give a user a role, then ask whether they hold a permission — and why.
err = client.Roles.AssignToUser(ctx, userID, organizationID, roleID)
check, err := client.Permissions.Check(ctx, &qeetid.CheckPermissionParams{
	UserID: userID, OrganizationID: organizationID, Permission: "billing.write", Explain: true,
})

// Relationship-based access: may this user view the document?
rel, err := client.Relationships.Check(ctx, organizationID, qeetid.CheckRelationParams{
	Object: "document:readme", Relation: "viewer", UserID: userID,
}, nil)

// Reword an email; Qeet ID adds the link, the expiry and the footer in the organization's brand.
tpl, err := client.EmailTemplates.Update(ctx, organizationID, "magic_link", qeetid.UpdateEmailTemplateParams{
	Content: qeetid.EmailLocalizedContent{
		Subject: "Sign in to {{organization_name}}", Heading: "Sign in", Message: "Use the button below.", ButtonText: "Sign in",
	},
	Translations: map[string]qeetid.EmailLocalizedContent{"hi": {Subject: "…", Heading: "…", Message: "…", ButtonText: "…"}},
})

// Directory sign-in answers with a token pair or a second-factor challenge — never both.
res, err := client.LDAP.Authenticate(ctx, connectionID, qeetid.LDAPAuthenticateParams{Username: "ada", Password: pw})
switch r := res.(type) {
case *qeetid.TokenPair:
	// signed in: r.AccessToken, r.RefreshToken
case *qeetid.MFAChallenge:
	// complete r.MFAToken at POST /v1/auth/mfa
}
```

### 🧪 Test organizations

A test organization is an organization of its own for development or staging, under yours: its people, applications
and settings are its own, it has your plan, and it isn't billed. Your plan caps how many you have.

```go
// Creating, joining and resetting one is a person's act: use their token, not an API key.
person, err := qeetid.NewClient(qeetid.WithTokenSource(qeetid.StaticToken(accessToken)))
staging, err := person.Organizations.CreateTestOrganization(ctx, organizationID, qeetid.CreateTestOrganizationParams{
	Slug: "acme-staging", Name: "Acme staging",
})
if apiErr, ok := errors.AsType[*qeetid.APIError](err); ok && apiErr.Code == qeetid.CodePlanLimit {
	// the plan's test_organizations limit is reached (apiErr.Metadata["limit"])
}

page, err := client.Organizations.ListTestOrganizations(ctx, organizationID) // an API key may list and read them
```

| Method | Needs |
|:--|:--|
| `ListTestOrganizations` · `GetTestOrganization` | `organization.read`; an API key will do |
| `CreateTestOrganization` · `JoinTestOrganization` | `organization.write` and a person's token (`CodeOrganizationTestNeedsPerson` otherwise) |
| `ResetTestOrganization` · `DeleteTestOrganization` | `organization.write`, a person's token and a recent step-up (`CodeStepUpRequired`) |

`Organization.ParentOrganizationID` names a test organization's parent (`IsTestOrganization` reports it), and every
token issued in one carries `test_organization`: `jwt.Claims.TestOrganization`, `Introspection.TestOrganization` and
`UserInfo.TestOrganization` are true there and false anywhere else, so your API can tell a test sign-in from a real one.
Billing changes inside a test organization are refused with `CodeOrganizationTestBilledByParent`.

## 🚨 Errors

```go
user, err := client.Users.Get(ctx, userID)
switch {
case errors.Is(err, qeetid.ErrNotFound):
	// no such user, or not visible to this credential
case err != nil:
	if apiErr, ok := errors.AsType[*qeetid.APIError](err); ok {
		log.Printf("qeet id: %d %s: %s (request ID %s)", apiErr.StatusCode, apiErr.Code, apiErr.Message, apiErr.RequestID)
	}
	return err
}
```

| Check | Matches |
|:--|:--|
| `errors.Is(err, qeetid.ErrInvalidRequest)` | 400 and 422, and OAuth errors other than `invalid_client` |
| `errors.Is(err, qeetid.ErrUnauthorized)` | 401, and OAuth `invalid_client` |
| `errors.Is(err, qeetid.ErrSessionRevoked)` | 401 `auth.session_revoked`: the session ended — sign the person in again |
| `errors.Is(err, qeetid.ErrPaymentRequired)` | 402: the organization's plan does not cover the request |
| `errors.Is(err, qeetid.ErrForbidden)` · `ErrNotFound` · `ErrConflict` | 403 · 404 · 409 |
| `errors.Is(err, qeetid.ErrRateLimited)` · `ErrUnavailable` | 429 · 503; `APIError.RetryAfter` says how long to wait |
| `errors.As(err, &apiErr)` with `*qeetid.APIError` | Any API error: `StatusCode`, stable `Code`, `Message`, `Detail`, `Fields`, `Metadata`, `RequestID`, `RetryAfter` |
| `errors.As(err, &oauthErr)` with `*qeetid.OAuthError` | Token endpoint errors in the RFC 6749 shape, with a typed `Code` such as `qeetid.OAuthInvalidGrant` |
| `errors.Is(err, context.DeadlineExceeded)` | Network failures wrap their cause |

Branch on `Code`, never on `Message`, comparing it with the `qeetid.Code…` constants — `qeetid.CodeStepUpRequired`,
`qeetid.CodeTargetOutranksCaller`, `qeetid.CodeUpgradeRequired` and the others. Error text never contains a credential.

## 🔁 Retries & timeouts

The client retries only when a retry cannot apply a request twice:

| Failure | Retried for |
|:--|:--|
| 🌐 Network error, 408, 500, 502, 503, 504 | GET and DELETE, and create calls carrying an idempotency key |
| ⏳ 429 or 503 **with** `Retry-After` — the server refused before acting | Every request |
| 🔄 409 `idempotency.in_progress` | Requests carrying an idempotency key |
| ⛔ 401, `auth.session_revoked` included, and any other 4xx | Never |

Backoff is exponential with jitter: between half and all of 500 ms × 2ⁿ, capped at 8 s. A `Retry-After` is honoured
exactly, up to `qeetid.MaxRetryAfter` (60 s); a longer one comes back to you in `APIError.RetryAfter`. The client never
sleeps past the context's deadline, and every attempt gets its own `WithTimeout`.

**Idempotency keys.** Nine calls accept one: `Users.Create`, `Groups.Create`, `Invitations.Create`,
`ServicePrincipals.Create`, `APIKeys.Create`, `Agents.Create`, `Webhooks.Create`, `Billing.Checkout` and
`Billing.PayInvoice`. The client sends a random key with them, which makes its own retries safe. Derive your own to
make retries across restarts or queue redeliveries safe too — any other call refuses the option:

```go
user, err := client.Users.Create(ctx, params, qeetid.WithIdempotencyKey("hr-import-2026-11-05-row-17"))
```

## 📄 Pagination

`List` methods return a `*qeetid.Page[T]` with `Items`, `NextCursor`, `Total` and `Truncated`. Cursor lists also have an
`All` method — a Go iterator that fetches the next page only when the loop needs it:

```go
for user, err := range client.Users.All(ctx, &qeetid.ListUsersParams{Limit: 100, Status: qeetid.UserStatusActive}) {
	if err != nil {
		return err
	}
	fmt.Println(user.Email) // break whenever you like; paging stops with the loop
}
```

Some lists come back whole but capped by the server. When such a list is longer than the cap, `Page.Truncated` is true:
narrow the request with a filter to see the rest.

## 🪝 Webhooks

Package [`webhook`](webhook) verifies the deliveries Qeet ID sends and parses them into typed events. Each delivery is
a POST whose body is `{id, type, organization_id, occurred_at, data}`, signed in `X-Qeet-Signature` with `sha256=` and the
HMAC-SHA256 of `X-Qeet-Timestamp`, a `.`, and the raw body.

```go
import "github.com/qeetgroup/qeet-id-go/webhook"

v, err := webhook.NewVerifier(os.Getenv("QEETID_WEBHOOK_SECRET"))
if err != nil {
	log.Fatal(err)
}
http.Handle("POST /webhooks/qeet-id", v.Handler(func(ctx context.Context, e *webhook.Event) error {
	switch e.Type {
	case webhook.UserCreated:
		var d webhook.UserData
		if err := e.DecodeData(&d); err != nil {
			return err
		}
		// provision d.UserID
	case webhook.SessionRevoked:
		var d webhook.SessionRevokedData
		if err := e.DecodeData(&d); err != nil {
			return err
		}
		// stop accepting Qeet ID session tokens (no client_id) whose sid is d.SessionID
	}
	return nil // 204 — return an error to answer 500, and Qeet ID retries later
}))
```

| | |
|:--|:--|
| ⚖️ **Constant time** | Signatures are compared with `hmac.Equal` |
| ⏱️ **Replay protection** | A timestamp more than five minutes from the verifier's clock is refused; `webhook.WithTolerance` changes the window |
| 🔄 **Secret rotation** | For 24 hours after a rotation Qeet ID sends two signatures; either one is accepted, and `webhook.WithSecret` lets you hold both secrets too |
| 🧾 **Typed events** | The whole event catalogue as `webhook.EventType` constants, with data types for user, group, session and claims events |
| 🧪 **Testing** | `webhook.Sign` builds signed deliveries for tests of your own handlers |

Handling the request yourself? Pass the raw body unchanged — re-encoding the JSON breaks the signature:

```go
body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
event, err := v.ConstructEvent(body, r.Header)
if errors.Is(err, webhook.ErrInvalidDelivery) {
	http.Error(w, "invalid signature", http.StatusUnauthorized)
	return
}
```

Deliveries are at least once and in no guaranteed order: deduplicate on `Event.ID`.

`session.revoked` reports the sessions of Qeet ID's own sign-in API and console. Their access tokens carry no
`client_id`, and their `sid` is the event's `SessionID`. It does not report an application's sign-ins: an
application's token (`client_id` set) names the hosted sign-in in `sid`, and no `session.revoked` is sent when that
ends, whether the person signs out, signs out everywhere or an administrator signs them out. To notice that before
the token expires, ask `client.OAuth.Introspect`, which reports such a token inactive.

Qeet ID signs its calls to your **authentication hooks** the same way, with the hook's secret, and sends two signatures
for 24 hours after the secret changes. Check a hook call with `Verify` against the raw body before you read it:

```go
hooks, err := webhook.NewVerifier(os.Getenv("QEETID_AUTH_HOOK_SECRET"))
if err := hooks.Verify(body, r.Header); err != nil {
	http.Error(w, "invalid signature", http.StatusUnauthorized)
	return
}
```

## 🔑 Verifying access tokens

Package [`jwt`](jwt) verifies Qeet ID access tokens in your own API, with no call to Qeet ID per request:

```go
import "github.com/qeetgroup/qeet-id-go/jwt"

meta, err := client.OAuth.Discover(ctx) // the issuer and the key set's address
v, err := jwt.NewVerifier(meta.Issuer, "https://api.example.com",
	jwt.WithOrganizations(os.Getenv("QEETID_ORGANIZATION_ID")), // your organization's ID
	jwt.WithJWKSURL(meta.JWKSURI))

mux.Handle("GET /invoices", v.Middleware(jwt.RequireScope("invoices.read")(http.HandlerFunc(
	func(w http.ResponseWriter, r *http.Request) {
		claims, _ := jwt.ClaimsFromContext(r.Context())
		fmt.Fprintln(w, claims.UserID, claims.OrganizationID, claims.SessionID)
	}))))
```

| | |
|:--|:--|
| 🔒 **Strict** | ES256 (and ML-DSA with `WithPostQuantum`), each key only in its own algorithm, a `kid` that names a published key, `exp` and `nbf` with 30 s leeway, issuer and audience both required, and the organization with `WithOrganizations` |
| 🔄 **Key rotation** | Keys cached for the key set's `Cache-Control` max-age (five minutes without one, kept between 30 s and an hour) and fetched again when a token names a new `kid` — no restart needed |
| 🧱 **Resilient** | Unknown key IDs trigger at most one fetch every 30 s; cached keys keep working through an outage of the key endpoint, until an hour after they were fetched |
| 🌐 **Middleware** | 401 for a missing or invalid token, 403 for a missing scope, 503 when the keys cannot be fetched |

**Pass `WithOrganizations`.** Every Qeet ID organization's tokens come from the same issuer, and a token requested
without a resource, such as a service principal's, has the same audience (`qeet-id`) in every organization. Issuer
and audience alone let another organization's token in, with the scopes its own owner gave it. With
`WithOrganizations`, a token whose `organization_id` is not yours is refused with `jwt.ErrOrganizationMismatch` (401
from the middleware). An API that serves several organizations passes each of their IDs.

The audience is your API's own: register its URL as a resource (`client.OAuthResources.Create`), and have your
applications ask for tokens for it, with `resource` on the authorization request or `Resource` on `ExchangeCode`,
`RefreshToken` or `ExchangeToken`. A token for one resource is refused by every other API, Qeet ID's own included.
Client credentials take no resource, so an API that accepts service principals' tokens verifies the audience
`qeet-id`, and `WithOrganizations` is then what keeps other organizations out.

An application can have its tokens signed with ML-DSA-65 or ML-DSA-87 (FIPS 204, RFC 9964) instead of ES256. Their
keys are published apart, at the discovery document's `pq_jwks_uri`. `WithPostQuantum` verifies both kinds:

```go
v, err := jwt.NewVerifier(meta.Issuer, "https://api.example.com", jwt.WithOrganizations(organizationID), jwt.WithPostQuantum())
```

The verifier reads the issuer's discovery document (`{issuer}/.well-known/openid-configuration`, which must name the
same issuer), takes the ML-DSA keys only from its `pq_jwks_uri` (https, on the origin of `jwks_uri`, redirects included) and the ES256 keys
only from its `jwks_uri`. Where Qeet ID has post-quantum tokens off, there is no `pq_jwks_uri` and the verifier verifies
ES256 alone. Without `WithPostQuantum`, an ML-DSA token is refused with `ErrUnsupportedAlgorithm`.

ML-DSA needs Go 1.27 or later (`crypto/mldsa`); built with Go 1.26, the verifier refuses ML-DSA tokens with
`ErrUnsupportedAlgorithm` and still verifies ES256 ones. ML-DSA tokens are about 4.4 KB (ML-DSA-65) or 6.2 KB (ML-DSA-87).

Local verification cannot see a session that ended before its token expired. Where revocation must take effect at once,
call `client.OAuth.Introspect`; for Qeet ID's own session tokens (no `client_id`), the `session.revoked` webhook also
tells you (see [Webhooks](#-webhooks)).

### 🛰️ MCP servers

An MCP server serves RFC 9728 metadata that names Qeet ID, and its refusals point MCP clients to it (MCP
authorization, revision 2025-11-25). `jwt.ProtectedResource` does both:

```go
mcp := jwt.ProtectedResource{Resource: "https://mcp.example.com", AuthorizationServer: meta.Issuer, ScopesSupported: []string{"files:read"}}
v, err := jwt.NewVerifier(meta.Issuer, mcp.Resource, jwt.WithOrganizations(organizationID), jwt.WithJWKSURL(meta.JWKSURI))

mux.Handle("GET /.well-known/oauth-protected-resource", mcp.MetadataHandler())
mux.Handle("POST /mcp", mcp.Middleware(v, "files:read")(mcpHandler)) // WWW-Authenticate: Bearer …, resource_metadata="…"
```

MCP clients register themselves (a client ID metadata document, or `client.OAuth.RegisterClient`, RFC 7591) and join
your organization on their first sign-in, unverified. `client.OIDCClients.SetSelfRegistrationPolicy` decides which may
(`ApprovalOpen`, `ApprovalRequired`, `ApprovalTrustedOnly`, trusted domains, scopes), and `client.OIDCClients.Approve`
lets one waiting for approval in.

## 🤝 OAuth

`client.OAuth` runs the requests in which your application is the OAuth client of Qeet ID. They authenticate the
application with its client ID and secret, not with the client's own credential:

```go
tok, err := client.OAuth.ExchangeCode(ctx, qeetid.ExchangeCodeParams{
	ClientID: appID, ClientSecret: appSecret,
	Code: code, RedirectURI: "https://app.example.com/callback", CodeVerifier: verifier,
})
if oauthErr, ok := errors.AsType[*qeetid.OAuthError](err); ok && oauthErr.Code == qeetid.OAuthInvalidGrant {
	// the code was used, has expired, or does not match
}
fmt.Println(tok.ExpiresIn, tok.Expiry())
```

| Method | Endpoint |
|:--|:--|
| `ClientCredentials` · `ExchangeCode` · `RefreshToken` · `ExchangeToken` · `PollDeviceToken` · `PollBackchannelToken` | `POST /v1/oauth/token`, the one token endpoint: `grant_type` chooses the flow |
| `AuthorizeDevice` · `AuthorizeBackchannel` | `POST /v1/oauth/device_authorization` · `POST /v1/oauth/bc-authorize` |
| `Introspect` · `Revoke` | `POST /oauth/introspect` · `POST /oauth/revoke` |
| `UserInfo` · `Discover` | `GET /v1/oauth/userinfo` · `GET /.well-known/openid-configuration` |
| `RegisterClient` | `POST /v1/oauth/register`: RFC 7591, a public client, no credentials sent; refusals are `OAuthInvalidRedirectURI` and `OAuthInvalidClientMetadata` |

### 🤖 Agents acting for people: delegation chains

`ExchangeToken` with an `ActorToken` hands a person's work to an AI agent (RFC 8693). The issued token keeps the
person as its subject and names the agent in `act`; when the agent hands the work on, the sub-agent goes outermost
and the agent nests beneath it. Scopes only ever narrow: the person's, what the agent holds, and the organization's
list. A planner agent delegating to a writer agent:

```go
// The planner acts for Ada: her token, the planner's own token (client credentials) as the actor.
forPlanner, err := client.OAuth.ExchangeToken(ctx, qeetid.TokenExchangeParams{
	ClientID: appID, ClientSecret: appSecret,
	SubjectToken: adasToken, ActorToken: plannerToken,
	Resource: "https://files.example.com/mcp",
})
// The planner hands one task to the writer: the chain grows to Ada → planner → writer.
forWriter, err := client.OAuth.ExchangeToken(ctx, qeetid.TokenExchangeParams{
	ClientID: appID, ClientSecret: appSecret,
	SubjectToken: forPlanner.AccessToken, ActorToken: writerToken, Scope: "files.read",
})
```

An MCP server or API reads the chain from the verified token, or asks introspection to explain it:

```go
claims, _ := jwt.ClaimsFromContext(r.Context())
for _, a := range claims.Chain() { // the planner first, then the writer
	log.Printf("%s %s acts for %s", a.ActorType, a.Subject, claims.Subject)
}

in, _ := client.OAuth.Introspect(ctx, qeetid.IntrospectParams{ClientID: id, ClientSecret: secret, Token: tok, Explain: true})
fmt.Println(in.Delegation.Summary) // "agent …, then agent … acts for user … with files.read, 2 of at most 2 exchanges deep."
for _, line := range in.Delegation.Trace {
	fmt.Println(line) // each hop: the application, the actor, the scopes granted and removed, and why
}
```

Introspection answers `Active: false` as soon as any agent in the chain is suspended or stopped by the kill switch.
`client.OAuthDelegation` sets the organization's ceilings and explains a token from its audit event:

```go
_, err = client.OAuthDelegation.SetPolicy(ctx, orgID, qeetid.SetDelegationPolicyParams{
	MaxDepth: 2,                                    // person → agent → sub-agent, no deeper
	Scopes:   []string{"files.read", "mail.draft"}, // the only scopes agents may be given
	MayAct:   &qeetid.MayAct{ActorTypes: []string{qeetid.ActorTypeAgent}, AgentsActFor: qeetid.AgentsActForSponsor},
})
explained, err := client.OAuthDelegation.Explain(ctx, orgID, tokenIDFromAuditEvent)
```

| Method | Endpoint |
|:--|:--|
| `OAuthDelegation.GetPolicy` · `SetPolicy` | `GET` · `PUT /v1/organizations/{organizationID}/oidc/delegation-policy` |
| `OAuthDelegation.Explain` | `GET /v1/organizations/{organizationID}/oidc/delegations/{tokenID}` |

## 🧪 Examples

Runnable examples sit beside the code (`example_test.go` in each package), and complete programs are in
[examples/](examples):

| Program | Shows |
|:--|:--|
| 🚀 [quickstart](examples/quickstart) | An API key, creating a user, assigning a role, paging through users |
| 🤖 [service-principal](examples/service-principal) | Client credentials and debug logging |
| 🪝 [webhook-receiver](examples/webhook-receiver) | Verifying and handling webhook deliveries |
| 🔑 [resource-server](examples/resource-server) | Protecting an API with access-token middleware |

**Left out on purpose:** calls that act for the signed-in person (`/v1/me`, `/v1/auth/*`, passkey and MFA enrolment),
browser redirect flows, the SCIM protocol endpoints identity providers call, and console features such as the activity
stream, search, notifications and the Qeet AI assistant.

## 🔨 Building

```sh
make ci     # gofmt, go vet, go build, go test -race, golangci-lint, govulncheck — what CI runs
```

Every command is in [CONTRIBUTING.md](CONTRIBUTING.md); what changed between versions is in the
[changelog](CHANGELOG.md).

## 📚 Learn more

| | |
|:--|:--|
| 📖 [docs.qeet.in](https://docs.qeet.in) | Qeet ID documentation |
| 🧩 [apis.qeet.in](https://apis.qeet.in) | The Qeet ID API reference |
| 🏗️ [Architecture](docs/architecture/ARCHITECTURE.md) | How the client, the `webhook` and `jwt` packages are built |
| 🧠 [Design decision](docs/design-decisions/ADR-0004-sdk-design.md) | The practices this SDK follows, with their sources |
| 🤝 [Contributing](CONTRIBUTING.md) | Setting up, commands, adding a method |
| 📝 [Changelog](CHANGELOG.md) | What's in each version |
| 🔒 [Security](SECURITY.md) | How to report a vulnerability |

---

<div align="center">

Made with 🧡 by Qeet Group · [⬆️ Back to top](#-qeet-id-for-go)

</div>
