# Changelog

All notable changes to the Qeet ID Go SDK are documented here. The format
follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the
project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- **Webhook events for account rights and consent.** `webhook.UserErased` (an account erased at its owner's
  request), `webhook.ConsentWithdrawn` (a person withdrew an application's access), and
  `webhook.ConsentPurposeGranted` and `webhook.ConsentPurposeWithdrawn` (a person answered a consent purpose), as
  the API now sends them.
- **Test organizations.** `Organizations.ListTestOrganizations`, `GetTestOrganization`,
  `CreateTestOrganization`, `JoinTestOrganization`, `ResetTestOrganization` and
  `DeleteTestOrganization` (`/v1/organizations/{organizationID}/test-organizations`), with
  `CreateTestOrganizationParams`, `TestOrganizationJoin`, `TestOrganizationReset` and
  `TestOrganizationResetCounts`. Creating, joining and resetting take a person's token
  (`WithTokenSource`); resetting and deleting also a recent step-up.
- `Organization.ParentOrganizationID` and `Organization.IsTestOrganization`.
- The `test_organization` claim: `jwt.Claims.TestOrganization`,
  `Introspection.TestOrganization` and `UserInfo.TestOrganization`, true only for a test
  organization.
- Error codes `CodePlanLimit`, `CodeOrganizationTestNeedsPerson`, `CodeOrganizationTestNested`
  and `CodeOrganizationTestBilledByParent`.
- **Delegation chains (RFC 8693).** `jwt.Actor` and `TokenActor` carry `ActorType`, `AgentID` and the nested `Act`;
  `jwt.Claims.Chain`, `Delegated` and `ActsFor`, and `Introspection.Chain`, list the actors from the first to act for
  the person to the current one. `Introspection.ExchangeDepth`; `IntrospectParams.Explain` asks for
  `Introspection.Delegation`, the chain explained hop by hop with each scope removed and why, a `Summary` and `Trace`.
- **`client.OAuthDelegation`:** `GetPolicy` and `SetPolicy` for the organization's ceilings (chain depth, the scopes a
  delegated token may hold, and `MayAct`: which actors may act, and whether agents act only for their sponsor), and
  `Explain` for one delegated token by its jti.
- `EmailDelivery.GetSendingDomain` and `EmailDelivery.VerifySendingDomain`: read the organization's
  sending domain (its DNS records with what the last check found, its status, and 30-day bounce and
  complaint rates) and check it now. Setting and removing it need a person's step-up, so an API key
  can't, and they aren't wrapped.
- **Workload identity federation.** `WithWorkloadIdentity(trustSourceID, identity, scopes...)` authenticates the
  client as a service principal by swapping the workload's own token for its access token (RFC 8693 token
  exchange at `POST /v1/oauth/token`), with no stored secret; the token is cached and renewed. Identity token
  sources: `IdentityTokenFile` (Kubernetes projected tokens, re-read each time), `IdentityTokenEnv` (GitLab CI
  `id_tokens`), `GitHubActionsIdentityToken`, `GoogleIdentityToken` (metadata server), `AzureManagedIdentityToken`
  (App Service endpoint or IMDS) and `IdentityTokenFunc` (AWS `sts:GetWebIdentityToken`, or any other). Settings
  may come from `QEET_ID_TRUST_SOURCE_ID` with `QEET_ID_IDENTITY_TOKEN_FILE` or `QEET_ID_IDENTITY_TOKEN`.
  `OAuth.ExchangeWorkloadToken` runs one exchange and `NewWorkloadTokenSource` gives the token itself.
- `WorkloadIdentity`: platform presets, trust sources (create, list, get, update, delete, test a token) and their
  rules (create, list, get, update, delete).
- **MCP servers:** `jwt.ProtectedResource` serves RFC 9728 protected resource metadata (`MetadataHandler`,
  `MetadataURL`) and wraps a `Verifier` in `Middleware` whose 401 and 403 challenges name it
  (`resource_metadata`) with the scopes needed; `jwt.WWWAuthenticate` builds such a challenge.
- **`OAuth.RegisterClient`:** RFC 7591 dynamic client registration of a public client; refusals are
  `*OAuthError`s `OAuthInvalidRedirectURI` and `OAuthInvalidClientMetadata`. `ProviderMetadata` gains
  `RegistrationEndpoint` and `ClientIDMetadataDocumentSupported`.
- **Self-registered applications:** `OIDCClients.Approve`, `OIDCClients.SelfRegistrationPolicy` and
  `OIDCClients.SetSelfRegistrationPolicy` (`ApprovalMode`); `OIDCClient` gains `Registration`, `ExternalClientID`,
  `Verified`, `PendingApproval`, `ApprovedAt`, `ApprovedBy` and `LastUsedAt`.
- **Sign-in by phone.** `AuthPolicy.PhoneSignIn` and `AuthPolicy.UpdatePhoneSignIn` read and replace an
  organization's sign-in by SMS or WhatsApp: on or off, its channels and countries (`PhoneSignInSettings`).
- `StartPhoneVerificationParams.Channel` sends the code by `"sms"` or `"whatsapp"`; second-factor types
  include `"whatsapp"`.
- Dormant-admin and grant-spike alerts: `Audit.PrivilegeAlertSettings` and `Audit.UpdatePrivilegeAlertSettings`
  (`PrivilegeAlertSettings`, `UpdatePrivilegeAlertSettingsParams`, which sends nil recipient lists as empty), and
  `Audit.SuspendFromAnomaly`, which suspends the account an anomaly is about and resolves it (`AnomalySuspension`).
  `AuditAnomaly` gains `Details` and `Resolution`, and the reasons `dormant_admin`, `admin_reactivated` and
  `grant_spike`.

### Fixed

- The README and doc comments said `session.revoked` reports every session whose `sid` a token names. It reports only
  Qeet ID's own sign-in API and console sessions (tokens without a `client_id`). An application's token names the
  hosted sign-in in `sid`, and its end is not reported: ask `OAuth.Introspect`.

### Security

- **`jwt.WithOrganizations`.** Every organization's tokens share one issuer, and tokens requested without a resource
  (a service principal's always) share one audience, so a verifier checking only the issuer and audience took another
  organization's token. With `jwt.WithOrganizations(ids...)`, a token whose `organization_id` isn't one of them is
  refused with the new `jwt.ErrOrganizationMismatch` (401 from the middleware). No ID, or an empty one, fails
  `NewVerifier`. `examples/resource-server` now requires `QEETID_ORGANIZATION_ID`, and the README and examples
  pass it.

## [0.2.0] — 2026-12-17

Follows the Qeet ID API as it is now: organization names throughout, and
one token endpoint for every OAuth grant. The server accepts neither the old
paths nor the old names, so code built on 0.1.0 has to move with it.
Every request the SDK sends was checked against the server's five OpenAPI
documents (`access`, `identity`, `federation`, `developer`, `operations`).

### Added

- **Encryption keys.** `EncryptionKeys.Get` reads what protects an organization's stored secrets: the data key's
  algorithm and strength, where it is kept, when it last changed, and how long backups and deleted organizations are
  kept (`GET /v1/organizations/{organizationID}/encryption-keys`, `policy.read`; 404 while key management is off).
- **ML-DSA tokens (post-quantum).** `jwt.WithPostQuantum()` makes a verifier accept the tokens of applications
  signed with ML-DSA-65 or ML-DSA-87 (FIPS 204, RFC 9964). It reads the issuer's discovery document, which must name
  the same issuer, and takes the ML-DSA keys from its `pq_jwks_uri` (now `ProviderMetadata.PQJWKSURI`), which must
  share the origin of `jwks_uri`, redirects included (no key fetch follows a redirect to plain http); without `pq_jwks_uri` (post-quantum off) it verifies ES256 alone. Each key verifies
  only its own algorithm. Needs Go 1.27 or later; with Go 1.26 an ML-DSA token is refused with
  `ErrUnsupportedAlgorithm`.
- `Organization.LogoURL`, and `LogoURL` on `CreateOrganizationParams` and
  `UpdateOrganizationParams`; `OrganizationPlanStarter`.
- `ListUsersParams`: `AdminsWithoutMFA`, `InGroup`, `IDs` and `Emails` (each
  sent once per value, up to 200) and `IncludeDeleted`, with `User.DeletedAt`
  and `UserStatusDeleted`. `UpdateUserParams.AvatarURL`. `UserStats.ByTeam`
  and `UserStats.ByLocation`.
- Cursor paging for the audit anomalies, email suppressions, email messages and
  deleted users lists (`Cursor` parameters), with `Audit.AllAnomalies`,
  `EmailDelivery.AllSuppressions`, `Users.AllDeleted` and
  `EmailMessages.NextCursor`.
- `AuthHook.PreviousSecretExpiresAt`. Auth-hook calls are signed as webhook
  deliveries are (`X-Qeet-Timestamp`, a `.` and the body, two signatures while a
  changed secret overlaps): `webhook.Verifier.Verify` checks them, refusing a
  stale timestamp.
- `SAMLServiceProviderParams.Status` (`SAMLServiceProviderStatus`).
- `DirectoryMappings.Truncated` and `IPRules.Truncated`.
- Audit chain reason codes `audit.chain_checkpoint_gone` and
  `audit.chain_checkpoint_unsigned`.
- Error code constants for `APIError.Code`: `CodeBadRequest`,
  `CodeStepUpRequired`, `CodeMFAEnrollmentRequired`, `CodeAddressNotAllowed`,
  `CodeOrganizationInactive`, `CodeOrganizationOwnerOnly`,
  `CodeOrganizationDeletionScheduled`, `CodeOrganizationRegionUnavailable`,
  `CodeOrganizationRegionReadOnly`, `CodeUpgradeRequired`,
  `CodeCheckoutRequired`, `CodeGrantExceedsCaller`, `CodeTargetIsOwner`,
  `CodeTargetOutranksCaller`, `CodeTrustChangeOutranksCaller`,
  `CodeRelationCheckTooComplex`, `CodeVerificationAttemptsExceeded`,
  `CodeVerificationCodeSendLimited`, `CodeVerificationDeliveryUnavailable`,
  `CodeVerificationEmailManaged`, `CodeResourceDomainUnverified`,
  `CodeResourceReserved` and `CodeTokenVaultProviderInUse`.

### Changed

- **Breaking: `EmailTemplates.Update`, `Preview` and `SendTest` take a template in the server's current shape.** The
  server refuses the old `subject`, `body` and `options` with 400, so updating a template failed.
  `UpdateEmailTemplateParams` is now `Content` (`EmailLocalizedContent`: `Subject`, `Preheader`, `Heading`,
  `Message`, `ButtonText`), `Translations` and `DefaultLocale`. `EmailTemplate` carries the same fields plus `Kind`
  (`code` or `link`) instead of `Subject`, `Body` and `Options`, and `EmailPreview` adds `Preheader`.
  `EmailTemplateOptions`, `EmailTemplateAlignment` and `EmailTemplatesCapabilities.RichText` are removed, as on the
  server.
  To update calling code: put the subject, heading, message and button text in `Content`, and move translations
  and the default language from `Options` to the top level.
- **Key caching in `jwt`.** Keys are cached for the key set's `Cache-Control` max-age (`DefaultKeyCacheTTL`, now
  five minutes, without one), kept between `MinKeyCacheTTL` (30 s, also for `no-store`) and `MaxKeyCacheTTL` (one
  hour); keys stop working an hour after they were fetched, also through an outage of the key endpoint.
  `WithKeyCacheTTL` is capped at an hour. An unknown `kid` refreshes at most every 30 s
  (`DefaultMinRefreshInterval`, was a minute).

### Breaking changes

- **Organizations.** `Tenants` is `Organizations`: `OrganizationsService`,
  `Organization`, `OrganizationStatus`, `OrganizationPlan`,
  `ListOrganizationsParams`, `CreateOrganizationParams`,
  `CreateOrganizationResult`, `UpdateOrganizationParams` and
  `OrganizationDeletion`. Every `TenantID` field is `OrganizationID` (JSON
  `organization_id`) and every `tenantID` argument is `organizationID`.
  Requests go to `/v1/organizations/{organizationID}/…` and
  `/v1/users/{userID}/organizations/{organizationID}/…` in place of the old
  `/v1/tenants/…` paths. Enumerations follow: `EmailTemplateDeliveryScopeOrganization`
  (`organization`), `AuthzDecidedByModelOrganization` (`organization`),
  `AuthzDecidedByReasonCodeAuthzNoOrganization` (`authz.no_organization`), and
  `User.HomeOrganizationName` (`home_organization_name`).
- **Access tokens.** `jwt.Claims.TenantID` is `OrganizationID`, read from the
  token's `organization_id` claim; so are `Introspection.OrganizationID`,
  `UserInfo.OrganizationID` and `TokenPair.OrganizationID`.
- **Webhooks.** `webhook.Event.TenantID` is `OrganizationID` (`organization_id`),
  as are the `OrganizationID` fields of `UserData`, `GroupMemberData` and
  `SessionRevokedData`. The events `TenantSuspended`, `TenantReactivated` and
  `TenantDeleted` are `OrganizationSuspended` (`organization.suspended`),
  `OrganizationReactivated` and `OrganizationDeleted`, and the session
  revocation reasons are `ReasonOrganizationSwitch` (`organization_switch`),
  `ReasonOrganizationSuspended` and `ReasonOrganizationDeleted`. The recorded
  test deliveries were signed again by the server's signing code.
- **One token endpoint.** `ExchangeCode`, `RefreshToken`, `ExchangeToken`,
  `PollDeviceToken` and `PollBackchannelToken` post to `POST /v1/oauth/token`,
  as `ClientCredentials` already did; `grant_type` chooses the flow.
  `/v1/oauth/token-code` is gone.
- **Agent tokens.** `Agents.Token` runs the client credentials grant at
  `POST /v1/oauth/token`, with the agent's ID and secret sent by HTTP Basic,
  and returns a `*Token` (with `ExpiresAt`); `AgentToken` is removed. Its
  refusals are `*OAuthError` values: `OAuthInvalidClient` for a wrong ID or
  secret, `OAuthUnauthorizedClient` for an agent that isn't active.
  `WithClientCredentials` and `OAuth.ClientCredentials` take an agent's ID and
  secret as well as a service principal's. `/v1/agents/token` is gone.
- **Cursor paging.** `ListUsersParams.Offset` is removed. The suspended users,
  directory errors and directory activity lists page by cursor:
  `ListSuspendedUsersParams`, `ListDirectoryErrorsParams` and
  `ListDirectoryActivityParams` take `Cursor` in place of `Offset`, and
  `SuspendedUsers`, `DirectoryErrors` and `DirectoryActivity` carry
  `NextCursor` in place of `Offset`.
- `BotTelemetry.Recent` is `BotTelemetry.Items`, as the server answers it.
- `UpdateOrganizationParams.Plan` is removed: the plan changes through
  `Billing`, and the server refuses it on update.
- `CreateGroupParams.OrganizationID` is removed: a group is created in the
  caller's organization.
- `SecurityPolicy.PasswordMinLength` and `PasswordComplexity` are removed: the
  server ignored them and never returned them; password rules are the auth
  policy's.
- `Audit.UpdateAnomalySettings` takes `UpdateAuditAnomalySettingsParams`, which
  sends all three settings and no organization ID.
- `SAMLConnections.Update` takes `UpdateSAMLConnectionParams`, which adds
  `AllowIDPInitiated`; `SAMLConnectionParams` stays for `Create`.
- `Users.StartEmailVerification` takes no parameters and
  `StartEmailVerificationParams` is removed: the server only ever verifies the
  calling person's address on file.
- `WebhookDisabledReasonNone` and `AuthHookLastOutcomeNone` are removed: the
  server never sends "None"; a null value reads as "".

## [0.1.0] — 2026-11-05

The first tagged version: a rebuild of the SDK against the Qeet ID 1.0 API
contract. The changes below are measured against the never-tagged 0.1.0
draft described further down.

### Breaking changes

- **Client construction.** `qeetid.New(qeetid.Config{...})` is replaced by
  `qeetid.NewClient(opts ...Option) (*Client, error)` with functional options:
  `WithAPIKey`, `WithClientCredentials`, `WithTokenSource`, `WithBaseURL`,
  `WithHTTPClient`, `WithTimeout`, `WithMaxRetries`, `WithRetryDelay`,
  `WithLogger` (`log/slog`), `WithUserAgentSuffix` and `WithHeader`. The
  `Logger` interface is gone. A base URL must use https (http only on a
  loopback host).
- **Every method** takes `context.Context` first and accepts
  `...RequestOption` last; list and filter parameters are pointers to
  parameter structs (`nil` sends none); request bodies are `...Params`
  structs.
- **Errors.** `qeetid.Error` is replaced by `*APIError`, which carries the
  whole error envelope (`Code`, `Message`, `Detail`, `Fields`, `Metadata`,
  `RequestID`, `RetryAfter`), and `*OAuthError` for the RFC 6749 errors of
  the OAuth endpoints. Sentinels `ErrInvalidRequest`, `ErrUnauthorized`,
  `ErrSessionRevoked`, `ErrPaymentRequired`, `ErrForbidden`, `ErrNotFound`,
  `ErrConflict`, `ErrRateLimited`, `ErrUnavailable` and `ErrNoCredentials`
  work with `errors.Is`. The `Is*` predicate methods are gone.
- **Lists** return `*Page[T]` (`Items`, `NextCursor`, `Truncated`, `Total`)
  instead of slices or per-resource page types; cursor lists keep an `All`
  iterator, which now yields `*T`.
- **Renamed services:** `Organizations` → `Tenants` (and `Organization` →
  `Tenant`), `Vault` → `Secrets`, `Policy` → `SecurityPolicy`,
  `Decisions` → `AuthZEN`, `Social` → `SocialProviders`, `SAML` → `SAMLConnections`, `OIDC`
  → `OIDCClients`, `AuditLogs` → `Audit`, `AdminLinks` → `AdminPortalLinks`;
  `BotDetection` and `RiskSettings` are folded into `Threats`, and `MFA.Reset`
  into `Users.ResetMFA`. `OAuth.Grants`, `OAuth.Devices` and
  `OAuth.SigningKeys` become `OAuthGrants`, `DeviceAuthorizations` and
  `SigningKeys`.
- **Token verification** moves from `Client.Sessions` to package `jwt`. The
  new verifier requires an issuer and an audience and refuses a token
  without a `kid`.
- **Webhook verification** moves from the root package to package `webhook`.
  The old functions signed the body alone and could not verify a real
  delivery.
- **Invitations:** `CreateInvitationResult.Token` is gone; the server sends
  the accept link only to the invited address. `Invitations.Create` returns
  an `InvitationResult` whose invitation reports whether its email went out.
- **LDAP sign-in:** `LDAP.Authenticate` returns a `SignInResult`, either a
  `*TokenPair` or an `*MFAChallenge`.
- **OAuth:** the token-exchange, introspection, revocation, device and
  backchannel calls take parameter structs and authenticate the calling
  application; token exchange now goes to `/v1/oauth/token-code`. The
  cookie-only `DeviceContext`, `DeviceDecision`, `BackchannelPending` and
  `BackchannelDecision`, the client-side `OAuth.Verify` helper,
  `Permissions.CheckAll` (use `AuthZEN.EvaluateBatch`) and
  `OAuth.SigningKeys.Rotate` (the endpoint no longer exists) are removed.
- **Models** follow the contract's field names and types: timestamps are
  `time.Time`, enumerations are typed string constants, and many fields
  were added, renamed or removed (see "Fixed").
- Go 1.26 or later is required.

### Added

- Service principal authentication with `WithClientCredentials`: tokens are
  cached, shared and renewed before they expire.
- Retries with exponential backoff and jitter that run only when safe, honour
  `Retry-After` (up to `MaxRetryAfter`) and never retry a 401 or
  `auth.session_revoked`.
- `Idempotency-Key` support (`WithIdempotencyKey`) on the nine calls that
  accept it; the client sends a random key with them by itself.
- `Page.Truncated` on the lists the server caps.
- `OAuthService`: `ClientCredentials`, `ExchangeCode`, `RefreshToken`,
  `ExchangeToken`, `AuthorizeDevice`, `PollDeviceToken`,
  `AuthorizeBackchannel`, `PollBackchannelToken`, `Introspect`, `Revoke`,
  `UserInfo` and `Discover`; `Token` exposes `expires_in` and `Expiry()`.
- Package `webhook`: `Verifier` with timestamp tolerance, secret rotation,
  constant-time comparison, typed events and a `net/http` handler.
- Package `jwt`: ES256 verification against the JWKS with key caching,
  rotation handling and `net/http` middleware.
- About 140 operations the previous draft did not cover, among them ABAC
  policies, AuthZEN batch evaluation and decision logs, role holders and
  permissions, user sessions, devices, passkeys and security posture,
  suspended-user review, group templates and import, domain settings and
  break-glass members, OIDC connections, OAuth resources, SAML metadata,
  certificates, assignments and group mappings, directory sync, SCIM tokens,
  webhook updates, secret rotation, delivery attempts and retries, API key,
  agent and service principal secret rotation, compliance evidence, email
  delivery reports and billing profile, trial and invoice payment.
- Runnable examples and four example programs.

### Fixed

- Requests and models now match the API contract, among them: `Users.Create`
  sends the required `tenant_id`; `Tenants.Create` returns the new tenant
  with its owner's token pair; `Tenants.Delete` reports the scheduled
  deletion; the security policy's durations are strings such as "720h", not
  nanoseconds; OIDC client creation and secret rotation return the secret
  the way the server sends it; SAML connections, auth policy, branding,
  webhooks, agents, secrets and billing types carry the server's fields.
- OAuth token endpoint errors are parsed from the RFC 6749 shape instead of
  being reported as `http_400`.
- Introspection authenticates the calling application, which the server
  requires.

### Removed

- `New`, `Config`, `Error`, `Logger`, `ListParams` and the per-resource page
  types, replaced as described above.
- `Discover` and `NewFromDiscovery`; use `Client.OAuth.Discover`, and pass
  its `JWKSURI` to `jwt.WithJWKSURL`.
- `VerifyWebhookSignature`, `ConstructEvent`, `ConstructEventFromRequest`,
  `WebhookEvent` and the webhook header constants; use package `webhook`.
- `Client.Sessions`, `Claims` and `VerifyOptions`; use package `jwt`.

The module still has no dependencies outside the standard library.

## 0.1.0 draft — 2026-07-10 (never tagged)

The first draft.

### Added

**Client**
- `qeetid.New(qeetid.Config{...})` — one client, every resource a
  `*XService` field directly on `Client` (comment-banner grouped in
  `client.go`: Identity / Authentication / Authorization / Administration —
  no nesting).
- `Config`: `APIKey`, `BaseURL`, `HTTPClient`, `Timeout`, `MaxRetries`,
  `Headers` (`http.Header`), `UserAgent`, `Logger`.
- Zero third-party dependencies — standard library only.

**Identity** — `Users` (CRUD, bulk create/import, recycle-bin, MFA reset,
email/phone verification, auto-pagination), `Organizations`,
`ServicePrincipals`, `Agents` (ephemeral tokens + full
suspend/resume/decommission/kill-all/sponsor-transfer lifecycle), `Domains`.

**Authentication** — `Sessions` (local ES256 JWT verification against
cached JWKS), `OAuth` (RFC 8693 token exchange, RFC 7662 introspection, RFC
7009 revocation, an MCP token guard, RFC 8628 device flow, CIBA, signing-key
rotation, grant/device-session admin views), `OIDC` (tenant-scoped client
CRUD + shadow-AI discovery/review), `SAML` (Qeet ID as SP), `SAMLProviders`
(Qeet ID as IdP — the mirror image of `SAML`, a distinct resource despite
the shared URL prefix), `SCIM` (tenant-admin provisioning config), `LDAP`
(connections, bind test, public authenticate passthrough), `Social`
(provider config, linked identities), `MFA` (admin-initiated factor reset —
the backend has no admin endpoint to list a user's factors), `Credentials`
(W3C Verifiable Credentials), `AuthHooks` (a multi-record collection:
list/create/update-by-id/delete-by-id, not a singleton), `AuthPolicy`,
`Policy` (an older, broader combined security-policy record alongside
`AuthPolicy`/`IPRules`), `IPRules` (rules, a dry-run `Check`, and
enforcement on/off).

**Authorization** — `Roles` (tenant-scoped create/list, user assignment,
permission grants — there is no per-role Get/Update/Delete in the backend),
`Permissions` (the platform's permission catalog, a user's effective
permissions, plus `Check`/`CheckAll`/`Explain` — RBAC with grant-path
explanation), `Groups` (membership + role bindings), `Relationships`
(Zanzibar-style ReBAC: tuple CRUD, recursive `Check` with `explain`, `Graph`
identity-graph expansion), `Decisions` (AuthZEN unified evaluation fronting
both RBAC and ReBAC).

**Administration** — `Branding`, `Invitations` (accepting an invite is
deliberately not wrapped — like login/signup, it's an end-user auth action),
`EmailTemplates` (a fixed catalog of resolved templates — list, get,
override, reset-to-default, preview-render), `APIKeys` (create, revoke,
list — no per-key Get or Rotate in the backend), `Vault` (encrypted secrets
store), `Webhooks` (management CRUD + HMAC-SHA256 inbound-delivery
verification via `ConstructEvent`/`ConstructEventFromRequest` — most
operations are scoped by the caller's own API key, not a tenant path
segment, and there is no Update), `AuditLogs` (hash-chain read +
whole-chain `Verify` + free-text search + behavioral-baseline anomaly
detection), `Analytics` (dashboard overview), `GDPR` (erasure + export
requests), `Billing`, `Retention`, `RateLimits`, `LogSinks` (SIEM
forwarding), `AdminLinks` (delegated admin-portal links).

**Cross-cutting**
- Auto-pagination: every listable resource has an `All(...)` method
  returning an `iter.Seq2[T, error]` (Go 1.23+ range-over-func).
- Automatic retry with exponential backoff + jitter on `429`/`5xx`
  (idempotent requests only for `5xx`).
- Typed `*qeetid.Error` with `Status`/`Code`/`Message`/`RequestID`/
  `RetryAfterSeconds` and `Is*` predicate helpers.
- Zero-config OIDC discovery (`Discover`, `NewFromDiscovery`) from
  `/.well-known/openid-configuration`.
- Optional per-request `Logger` observability hook — no logging dependency
  baked into the core.

### Notes

Every resource, path, and field shape in this release was verified directly
against the live Qeet ID backend's OpenAPI specs and (where the spec body
was still generic) the actual Go handler/domain structs — not assumed from
documentation. See [docs/architecture/ARCHITECTURE.md](docs/architecture/ARCHITECTURE.md)
for the internal package layout and [docs/design-decisions/](docs/design-decisions/)
for the API-shape trade-offs (single package vs. per-resource packages, flat
vs. grouped `Client` fields).

[Unreleased]: https://github.com/qeetgroup/qeet-id-go/compare/v0.2.0...HEAD
[0.2.0]: https://github.com/qeetgroup/qeet-id-go/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/qeetgroup/qeet-id-go/releases/tag/v0.1.0
