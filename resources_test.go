package qeetid

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestAllWalksEveryPage(t *testing.T) {
	f := &fakeAPI{answers: []func(*http.Request) *http.Response{
		func(r *http.Request) *http.Response {
			switch r.URL.Query().Get("cursor") {
			case "":
				return response(200, `{"items":[{"id":"u1"},{"id":"u2"}],"next_cursor":"c2","total":3}`)
			case "c2":
				return response(200, `{"items":[{"id":"u3"}],"next_cursor":""}`)
			}
			return response(400, `{"error":{"code":"bad_request","message":"invalid cursor"}}`)
		},
	}}
	c := newFakeClient(t, f)
	var ids []string
	for u, err := range c.Users.All(context.Background(), &ListUsersParams{Limit: 2, Status: UserStatusActive}) {
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, u.ID)
	}
	if strings.Join(ids, ",") != "u1,u2,u3" {
		t.Fatalf("ids = %v", ids)
	}
	calls := f.calls()
	if len(calls) != 2 {
		t.Fatalf("fetched %d pages, want 2", len(calls))
	}
	q, _ := url.ParseQuery(calls[1].query)
	if q.Get("cursor") != "c2" || q.Get("limit") != "2" || q.Get("status") != "active" {
		t.Errorf("second page query = %s", calls[1].query)
	}
}

func TestAllStopsWhenTheLoopBreaks(t *testing.T) {
	f := &fakeAPI{answers: []func(*http.Request) *http.Response{answer(200, `{"items":[{"id":"a"},{"id":"b"}],"next_cursor":"next"}`)}}
	c := newFakeClient(t, f)
	for _, err := range c.Audit.All(context.Background(), "t1", nil) {
		if err != nil {
			t.Fatal(err)
		}
		break
	}
	if n := len(f.calls()); n != 1 {
		t.Fatalf("fetched %d pages after break, want 1", n)
	}
}

func TestAllYieldsErrorOnce(t *testing.T) {
	f := &fakeAPI{answers: []func(*http.Request) *http.Response{
		answer(200, `{"items":[{"id":"a"}],"next_cursor":"c2"}`),
		answer(403, `{"error":{"code":"forbidden","message":"no"}}`),
	}}
	c := newFakeClient(t, f)
	var items, errs int
	for g, err := range c.OAuthGrants.All(context.Background(), "t1", &ListOAuthGrantsParams{ClientID: "app"}) {
		if err != nil {
			errs++
			if g != nil || !errors.Is(err, ErrForbidden) {
				t.Fatalf("(%v, %v), want (nil, forbidden)", g, err)
			}
			continue
		}
		items++
	}
	if items != 1 || errs != 1 {
		t.Fatalf("items = %d, errors = %d", items, errs)
	}
}

func TestAllStopsOnARepeatedCursor(t *testing.T) {
	f := &fakeAPI{answers: []func(*http.Request) *http.Response{
		answer(200, `{"items":[{"id":"a"}],"next_cursor":"c1"}`),
		answer(200, `{"items":[{"id":"b"}],"next_cursor":"c2"}`),
		answer(200, `{"items":[{"id":"c"}],"next_cursor":"c1"}`),
	}}
	c := newFakeClient(t, f)
	n := 0
	for _, err := range c.Webhooks.AllDeliveries(context.Background(), "w1", nil) {
		if err != nil {
			t.Fatal(err)
		}
		n++
	}
	if n != 3 || len(f.calls()) != 3 {
		t.Fatalf("items = %d, pages = %d, want 3 and 3", n, len(f.calls()))
	}
}

func TestCappedListReportsTruncated(t *testing.T) {
	f := &fakeAPI{answers: []func(*http.Request) *http.Response{answer(200, `{"items":[{"id":"a1","name":"triage"}],"truncated":true}`)}}
	c := newFakeClient(t, f)
	page, err := c.Agents.List(context.Background(), "t1")
	if err != nil {
		t.Fatal(err)
	}
	if !page.Truncated || page.HasMore() || len(page.Items) != 1 || page.Items[0].Name != "triage" {
		t.Fatalf("page = %+v", page)
	}
}

func TestInvitationCreateCarriesNoToken(t *testing.T) {
	// The server no longer returns the invitation's token: the accept link goes
	// only to the invited address.
	if _, ok := hasJSONField(InvitationResult{}, "token"); ok {
		t.Fatal("InvitationResult has a token field")
	}
	body := `{"invite":{"id":"i1","organization_id":"t1","email":"ada@example.com","role_id":null,"status":"pending",
		"expires_at":"2026-11-12T10:00:00Z","created_at":"2026-11-05T10:00:00Z","accepted_at":null,
		"delivery":{"status":"not_sent","code":"email.suppressed","message":"The address bounced before."}}}`
	f := &fakeAPI{answers: []func(*http.Request) *http.Response{answer(201, body)}}
	c := newFakeClient(t, f)
	res, err := c.Invitations.Create(context.Background(), CreateInvitationParams{OrganizationID: "t1", Email: "ada@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Invite.ID != "i1" || res.Invite.Delivery.Status != "not_sent" || res.Invite.Delivery.Code != "email.suppressed" {
		t.Fatalf("result = %+v", res)
	}
	var sent map[string]any
	if err := json.Unmarshal([]byte(f.calls()[0].body), &sent); err != nil {
		t.Fatal(err)
	}
	if _, ok := sent["role_id"]; ok {
		t.Errorf("role_id sent although unset: %s", f.calls()[0].body)
	}
}

func hasJSONField(v any, name string) (string, bool) {
	b, _ := json.Marshal(v)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	_, ok := m[name]
	return name, ok
}

func TestLDAPAuthenticate(t *testing.T) {
	pair := `{"access_token":"at","token_type":"Bearer","expires_at":"2026-11-05T10:10:00Z","refresh_token":"rt",
		"session_expires_at":"2026-11-06T10:00:00Z","idle_expires_at":"2026-11-05T11:00:00Z",
		"session_id":"s1","user_id":"u1","organization_id":"t1"}`
	challenge := `{"mfa_required":true,"mfa_token":"mt","methods":["totp","sms"],
		"factors":[{"type":"totp"},{"type":"sms","id":"f1","destination":"+91 ••••• •4321"}]}`
	f := &fakeAPI{answers: []func(*http.Request) *http.Response{answer(200, pair), answer(200, challenge)}}
	c := newFakeClient(t, f)
	ctx := context.Background()
	params := LDAPAuthenticateParams{Username: "ada", Password: "correct horse"}

	res, err := c.LDAP.Authenticate(ctx, "conn-1", params)
	if err != nil {
		t.Fatal(err)
	}
	tp, ok := res.(*TokenPair)
	if !ok || tp.AccessToken != "at" || tp.RefreshToken != "rt" || tp.OrganizationID != "t1" {
		t.Fatalf("first result = %#v, want a *TokenPair", res)
	}

	res, err = c.LDAP.Authenticate(ctx, "conn-1", params)
	if err != nil {
		t.Fatal(err)
	}
	ch, ok := res.(*MFAChallenge)
	if !ok || ch.MFAToken != "mt" || len(ch.Factors) != 2 || ch.Factors[1].ID != "f1" {
		t.Fatalf("second result = %#v, want an *MFAChallenge", res)
	}

	got := f.calls()[0]
	if got.path != "/ldap/conn-1/authenticate" || got.header.Get("Authorization") != "" {
		t.Errorf("request = %s %s with Authorization %q", got.method, got.path, got.header.Get("Authorization"))
	}
}

func TestUpdateGroupParentStates(t *testing.T) {
	parent := "g-parent"
	cases := []struct {
		params UpdateGroupParams
		want   string
	}{
		{UpdateGroupParams{Name: new("eng")}, `{"name":"eng"}`},
		{UpdateGroupParams{ParentID: &parent}, `{"parent_id":"g-parent"}`},
		{UpdateGroupParams{MoveToTop: true}, `{"parent_id":null}`},
	}
	for _, tc := range cases {
		b, err := json.Marshal(tc.params)
		if err != nil || string(b) != tc.want {
			t.Errorf("Marshal(%+v) = %s, %v; want %s", tc.params, b, err, tc.want)
		}
	}
	if _, err := json.Marshal(UpdateGroupParams{ParentID: &parent, MoveToTop: true}); err == nil {
		t.Error("ParentID with MoveToTop accepted")
	}
}

func TestUsersImport(t *testing.T) {
	f := &fakeAPI{answers: []func(*http.Request) *http.Response{answer(200, `{"succeeded":2,"failed":0,"created":[{"line":1,"email":"a@x.in","id":"u1"}]}`)}}
	c := newFakeClient(t, f)
	file := []byte("{\"email\":\"a@x.in\"}\n{\"email\":\"b@x.in\"}\n")
	res, err := c.Users.Import(context.Background(), ImportSourceAuth0, file)
	if err != nil {
		t.Fatal(err)
	}
	got := f.calls()[0]
	if got.query != "source=auth0" || got.header.Get("Content-Type") != "application/x-ndjson" || got.body != string(file) {
		t.Errorf("request = %+v", got)
	}
	if res.Succeeded != 2 || len(res.Created) != 1 {
		t.Errorf("result = %+v", res)
	}
	if _, err := c.Users.Import(context.Background(), "okta", file); err == nil {
		t.Error("unknown source accepted")
	}
}

func TestQueryEncoding(t *testing.T) {
	f := &fakeAPI{answers: []func(*http.Request) *http.Response{answer(200, `{"allowed":true}`)}}
	c := newFakeClient(t, f)
	res, err := c.Permissions.Check(context.Background(), &CheckPermissionParams{
		UserID: "u1", OrganizationID: "t1", Permission: "billing.write", Explain: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Allowed {
		t.Error("Allowed = false")
	}
	q, _ := url.ParseQuery(f.calls()[0].query)
	if q.Get("user_id") != "u1" || q.Get("organization_id") != "t1" || q.Get("permission") != "billing.write" || q.Get("explain") != "true" {
		t.Errorf("query = %v", q)
	}
	f2 := &fakeAPI{answers: []func(*http.Request) *http.Response{answer(200, `{"items":[]}`)}}
	c2 := newFakeClient(t, f2)
	if _, err := c2.Users.List(context.Background(), &ListUsersParams{EmailVerified: new(false)}); err != nil {
		t.Fatal(err)
	}
	if q := f2.calls()[0].query; q != "email_verified=false" {
		t.Errorf("query = %q, want email_verified=false", q)
	}
}

// TestListUsersNamesPeople checks the filters that name members: id and email
// repeat, one value each.
func TestListUsersNamesPeople(t *testing.T) {
	f := &fakeAPI{answers: []func(*http.Request) *http.Response{answer(200,
		`{"items":[{"id":"u2","status":"deleted","deleted_at":"2026-11-01T09:00:00Z"}],"total":1}`)}}
	c := newFakeClient(t, f)
	page, err := c.Users.List(context.Background(), &ListUsersParams{
		IDs: []string{"u1", "u2"}, Emails: []string{"Ada@Example.com"}, IncludeDeleted: true,
		AdminsWithoutMFA: new(true), InGroup: new(false), Limit: 200,
	})
	if err != nil {
		t.Fatal(err)
	}
	q, _ := url.ParseQuery(f.calls()[0].query)
	if got := q["id"]; len(got) != 2 || got[0] != "u1" || got[1] != "u2" {
		t.Errorf("id = %v, want both", got)
	}
	if q.Get("email") != "Ada@Example.com" || q.Get("include_deleted") != "true" ||
		q.Get("admins_without_mfa") != "true" || q.Get("in_group") != "false" || q.Has("offset") {
		t.Errorf("query = %v", q)
	}
	if u := page.Items[0]; u.Status != UserStatusDeleted || u.DeletedAt == nil {
		t.Errorf("user = %+v", u)
	}
}

// TestCursorListsWithSummaries checks that the lists answering a summary
// beside their page send the cursor back and read next_cursor.
func TestCursorListsWithSummaries(t *testing.T) {
	f := &fakeAPI{answers: []func(*http.Request) *http.Response{
		answer(200, `{"items":[],"next_cursor":"c2","total":3,"limit":1,"summary":{}}`),
		answer(200, `{"items":[],"next_cursor":"c3","total":3,"limit":1,"summary":{},"volume":[]}`),
		answer(200, `{"items":[],"next_cursor":"c4","total":3,"limit":1,"summary":{}}`),
		answer(200, `{"items":[],"next_cursor":"c5"}`),
	}}
	c := newFakeClient(t, f)
	ctx := context.Background()
	errs, err := c.Directory.ListErrors(ctx, "o1", &ListDirectoryErrorsParams{Cursor: "c1"})
	if err != nil || errs.NextCursor != "c2" {
		t.Fatalf("ListErrors = %+v, %v", errs, err)
	}
	activity, err := c.Directory.ListActivity(ctx, "o1", &ListDirectoryActivityParams{Cursor: "c2"})
	if err != nil || activity.NextCursor != "c3" {
		t.Fatalf("ListActivity = %+v, %v", activity, err)
	}
	suspended, err := c.Users.ListSuspended(ctx, &ListSuspendedUsersParams{Cursor: "c3"})
	if err != nil || suspended.NextCursor != "c4" {
		t.Fatalf("ListSuspended = %+v, %v", suspended, err)
	}
	messages, err := c.EmailDelivery.ListMessages(ctx, "o1", &ListEmailMessagesParams{To: "a@example.com", Cursor: "c4"})
	if err != nil || messages.NextCursor != "c5" {
		t.Fatalf("ListMessages = %+v, %v", messages, err)
	}
	for i, want := range []string{"c1", "c2", "c3", "c4"} {
		q, _ := url.ParseQuery(f.calls()[i].query)
		if q.Get("cursor") != want || q.Has("offset") {
			t.Errorf("call %d query = %v, want cursor %s", i, q, want)
		}
	}
}

func TestEncryptionKeysDecode(t *testing.T) {
	f := &fakeAPI{answers: []func(*http.Request) *http.Response{
		func(*http.Request) *http.Response {
			return response(200, `{"algorithm":"AES-256-GCM","strength_bits":256,"custody":"aws_kms","last_rotated_at":null,"rotation_days":365,"backups_kept_days":7,"purge_after_days":30}`)
		},
		func(*http.Request) *http.Response {
			return response(200, `{"algorithm":"AES-256-GCM","strength_bits":256,"custody":"server_setting","last_rotated_at":"2026-12-01T10:00:00Z","rotation_days":365,"backups_kept_days":7,"purge_after_days":30}`)
		},
	}}
	c := newFakeClient(t, f)
	k, err := c.EncryptionKeys.Get(context.Background(), "org-1")
	if err != nil {
		t.Fatal(err)
	}
	if k.Algorithm != "AES-256-GCM" || k.StrengthBits != 256 || k.Custody != EncryptionKeyCustodyAWSKMS || k.LastRotatedAt != nil ||
		k.RotationDays != 365 || k.BackupsKeptDays != 7 || k.PurgeAfterDays != 30 {
		t.Errorf("first = %+v", k)
	}
	k, err = c.EncryptionKeys.Get(context.Background(), "org-1")
	if err != nil {
		t.Fatal(err)
	}
	if k.Custody != EncryptionKeyCustodyServerSetting || k.LastRotatedAt == nil || k.LastRotatedAt.Format("2006-01-02") != "2026-12-01" {
		t.Errorf("second = %+v", k)
	}
}

// templateAnswer is a template as the server answers it.
const templateAnswer = `{"key":"magic_link","name":"Magic link","description":"Signs in with a link.","kind":"link",
	"content":{"subject":"Sign in to {{organization_name}}","preheader":"Your link","heading":"Sign in","message":"Use the button below.","button_text":"Sign in"},
	"translations":{"hi":{"subject":"साइन इन करें","heading":"साइन इन","message":"नीचे दिए बटन का उपयोग करें।","button_text":"साइन इन"}},
	"default_locale":"en","variables":["organization_name","email","ttl"],"custom":true,"delivery_scope":"organization"}`

func TestEmailTemplateUpdateSendsTheEditorShape(t *testing.T) {
	f := &fakeAPI{answers: []func(*http.Request) *http.Response{answer(200, templateAnswer)}}
	c := newFakeClient(t, f)
	tpl, err := c.EmailTemplates.Update(context.Background(), "org-1", "magic_link", UpdateEmailTemplateParams{
		Content:       EmailLocalizedContent{Subject: "Sign in to {{organization_name}}", Heading: "Sign in", Message: "Use the button below.", ButtonText: "Sign in"},
		Translations:  map[string]EmailLocalizedContent{"hi": {Subject: "साइन इन करें", Heading: "साइन इन", Message: "नीचे दिए बटन का उपयोग करें।", ButtonText: "साइन इन"}},
		DefaultLocale: "en",
	})
	if err != nil {
		t.Fatal(err)
	}
	var sent struct {
		Content       map[string]any            `json:"content"`
		Translations  map[string]map[string]any `json:"translations"`
		DefaultLocale string                    `json:"default_locale"`
		Subject       *string                   `json:"subject"`
		Body          *string                   `json:"body"`
		Options       any                       `json:"options"`
	}
	if err := json.Unmarshal([]byte(f.calls()[0].body), &sent); err != nil {
		t.Fatal(err)
	}
	if sent.Subject != nil || sent.Body != nil || sent.Options != nil {
		t.Errorf("sent an old field: %s", f.calls()[0].body)
	}
	if sent.Content["heading"] != "Sign in" || sent.Content["button_text"] != "Sign in" || sent.Translations["hi"]["message"] == nil || sent.DefaultLocale != "en" {
		t.Errorf("body = %s", f.calls()[0].body)
	}
	if _, ok := sent.Content["preheader"]; ok {
		t.Errorf("empty preheader sent: %s", f.calls()[0].body)
	}
	if tpl.Kind != EmailTemplateKindLink || tpl.Content.Heading != "Sign in" || tpl.Content.ButtonText != "Sign in" ||
		tpl.Translations["hi"].Heading != "साइन इन" || tpl.DefaultLocale != "en" || !tpl.Custom ||
		tpl.DeliveryScope != EmailTemplateDeliveryScopeOrganization || len(tpl.Variables) != 3 {
		t.Errorf("template = %+v", tpl)
	}
}

func TestEmailTemplateListAndPreview(t *testing.T) {
	f := &fakeAPI{answers: []func(*http.Request) *http.Response{
		answer(200, `{"items":[`+templateAnswer+`],"capabilities":{"localization":true,"test_email":false}}`),
		answer(200, `{"subject":"Sign in to Brightleaf","preheader":"Your link","body":"Sign in","html":"<p>Sign in</p>","locale":"en"}`),
		answer(202, `{"status":"accepted"}`),
	}}
	c := newFakeClient(t, f)
	ctx := context.Background()
	list, err := c.EmailTemplates.List(ctx, "org-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 1 || list.Items[0].Content.Subject == "" || !list.Capabilities.Localization || list.Capabilities.TestEmail {
		t.Errorf("list = %+v", list)
	}
	draft := &UpdateEmailTemplateParams{Content: EmailLocalizedContent{Subject: "s", Heading: "h", Message: "m", ButtonText: "b"}}
	p, err := c.EmailTemplates.Preview(ctx, "org-1", "magic_link", PreviewEmailTemplateParams{Locale: "en", Draft: draft})
	if err != nil {
		t.Fatal(err)
	}
	if p.Preheader != "Your link" || p.HTML == "" || p.Body != "Sign in" {
		t.Errorf("preview = %+v", p)
	}
	res, err := c.EmailTemplates.SendTest(ctx, "org-1", "magic_link", SendTestEmailParams{Draft: *draft})
	if err != nil || res.Status != TestEmailStatusAccepted {
		t.Fatalf("send test: %+v %v", res, err)
	}
	for i, want := range []string{
		`{"locale":"en","draft":{"content":{"subject":"s","heading":"h","message":"m","button_text":"b"}}}`,
		`{"draft":{"content":{"subject":"s","heading":"h","message":"m","button_text":"b"}}}`,
	} {
		if got := f.calls()[i+1].body; got != want {
			t.Errorf("body %d = %s, want %s", i+1, got, want)
		}
	}
}

const testOrganizationJSON = `{"id":"to-1","slug":"acme-staging","name":"Acme staging","status":"active","plan":"free",
	"region":"ap-south-1","logo_url":"","metadata":{},"created_at":"2026-12-11T09:30:00Z","updated_at":"2026-12-11T09:30:00Z",
	"deletion_due_at":null,"parent_organization_id":"org-1"}`

func TestTestOrganizationsActAsThePerson(t *testing.T) {
	f := &fakeAPI{answers: []func(*http.Request) *http.Response{
		answer(201, testOrganizationJSON),
		answer(200, `{"items":[`+testOrganizationJSON+`],"truncated":true}`),
		answer(200, `{"organization":`+testOrganizationJSON+`,"joined":false}`),
		answer(200, `{"organization":`+testOrganizationJSON+`,"reset":{"rows_deleted":{"auth.oidc_clients":2,"rbac.user_roles":14},
			"accounts_removed":12,"accounts_detached":1}}`),
		answer(204, ``),
	}}
	c, err := NewClient(
		WithTokenSource(StaticToken("eyJ.person")),
		WithBaseURL("https://api.example.test"),
		WithHTTPClient(&http.Client{Transport: roundTripFunc(f.roundTrip)}),
	)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	org, err := c.Organizations.CreateTestOrganization(ctx, "org-1", CreateTestOrganizationParams{Slug: "acme-staging", Name: "Acme staging"})
	if err != nil {
		t.Fatal(err)
	}
	if org.ParentOrganizationID == nil || *org.ParentOrganizationID != "org-1" || !org.IsTestOrganization() || org.Plan != OrganizationPlanFree {
		t.Fatalf("organization = %+v", org)
	}
	if got := f.calls()[0].body; got != `{"slug":"acme-staging","name":"Acme staging"}` {
		t.Errorf("body = %s", got)
	}

	page, err := c.Organizations.ListTestOrganizations(ctx, "org-1")
	if err != nil {
		t.Fatal(err)
	}
	if !page.Truncated || page.HasMore() || len(page.Items) != 1 || !page.Items[0].IsTestOrganization() {
		t.Fatalf("page = %+v", page)
	}

	joined, err := c.Organizations.JoinTestOrganization(ctx, "org-1", "to-1")
	if err != nil {
		t.Fatal(err)
	}
	if joined.Joined || joined.Organization.ID != "to-1" {
		t.Fatalf("join = %+v", joined)
	}

	reset, err := c.Organizations.ResetTestOrganization(ctx, "org-1", "to-1")
	if err != nil {
		t.Fatal(err)
	}
	if reset.Reset.RowsDeleted["auth.oidc_clients"] != 2 || reset.Reset.AccountsRemoved != 12 || reset.Reset.AccountsDetached != 1 ||
		reset.Organization.ID != "to-1" {
		t.Fatalf("reset = %+v", reset)
	}

	if err := c.Organizations.DeleteTestOrganization(ctx, "org-1", "to-1"); err != nil {
		t.Fatal(err)
	}
	for i, call := range f.calls() {
		if got := call.header.Get("Authorization"); got != "Bearer eyJ.person" {
			t.Errorf("call %d: Authorization = %q, want the person's token", i, got)
		}
	}
}

func TestOrganizationWithoutParentIsNotATest(t *testing.T) {
	var org Organization
	if err := json.Unmarshal([]byte(`{"id":"org-1","parent_organization_id":null}`), &org); err != nil {
		t.Fatal(err)
	}
	if org.IsTestOrganization() || org.ParentOrganizationID != nil {
		t.Fatalf("organization = %+v", org)
	}
	if (*Organization)(nil).IsTestOrganization() {
		t.Error("a nil organization is a test organization")
	}
}

func TestTestOrganizationRefusals(t *testing.T) {
	cases := []struct {
		status   int
		body     string
		sentinel error
		code     string
	}{
		{403, `{"error":{"code":"organization.test_needs_person","message":"A person must do this."}}`, ErrForbidden, CodeOrganizationTestNeedsPerson},
		{402, `{"error":{"code":"billing.plan_limit","message":"You've reached your plan's limit.",
			"metadata":{"resource":"test_organizations","limit":1,"required_plan":"pro"}}}`, ErrPaymentRequired, CodePlanLimit},
		{409, `{"error":{"code":"organization.test_nested","message":"A test organization can't have its own."}}`, ErrConflict, CodeOrganizationTestNested},
	}
	for _, tc := range cases {
		t.Run(tc.code, func(t *testing.T) {
			f := &fakeAPI{answers: []func(*http.Request) *http.Response{answer(tc.status, tc.body)}}
			c := newFakeClient(t, f)
			_, err := c.Organizations.CreateTestOrganization(context.Background(), "org-1", CreateTestOrganizationParams{Slug: "s", Name: "n"})
			var apiErr *APIError
			if !errors.Is(err, tc.sentinel) || !errors.As(err, &apiErr) || apiErr.Code != tc.code {
				t.Fatalf("err = %v, want %s", err, tc.code)
			}
			if tc.code == CodePlanLimit && apiErr.Metadata["resource"] != "test_organizations" {
				t.Errorf("metadata = %v", apiErr.Metadata)
			}
			if n := len(f.calls()); n != 1 {
				t.Errorf("sent %d requests, want 1: a refused write is never retried", n)
			}
		})
	}
}

func TestPrivilegeAlertSettingsSendEmptyListsAndReadAlerts(t *testing.T) {
	settings := `{"organization_id":"t1","dormant_admins":{"enabled":true,"days":45},"grant_spikes":{"enabled":true,"min_grants":25},
		"recipients":{"owners":false,"user_ids":[],"emails":["security@example.com"]},"updated_at":"2027-01-12T09:30:00Z"}`
	anomalies := `{"items":[{"id":"a1","score":0.95,"reasons":["admin_reactivated"],"status":"resolved","resolution":"suspended",
		"details":{"inactive_days":101,"sign_in_event_id":"e2"}}]}`
	f := &fakeAPI{answers: []func(*http.Request) *http.Response{answer(200, settings), answer(200, anomalies)}}
	c := newFakeClient(t, f)
	got, err := c.Audit.UpdatePrivilegeAlertSettings(context.Background(), "t1", UpdatePrivilegeAlertSettingsParams{
		DormantAdmins: DormantAdminAlertSettings{Enabled: true, Days: 45},
		GrantSpikes:   GrantSpikeAlertSettings{Enabled: true, MinGrants: 25},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.DormantAdmins.Days != 45 || got.Recipients.Emails[0] != "security@example.com" || got.UpdatedAt == nil {
		t.Fatalf("settings = %+v", got)
	}
	if body := f.calls()[0].body; !strings.Contains(body, `"user_ids":[]`) || !strings.Contains(body, `"emails":[]`) {
		t.Errorf("nil lists sent as %s, want empty lists", body)
	}
	page, err := c.Audit.ListAnomalies(context.Background(), "t1", nil)
	if err != nil {
		t.Fatal(err)
	}
	a := page.Items[0]
	if a.Reasons[0] != AuditAnomalyReasonAdminReactivated || a.Resolution != AuditAnomalyResolutionSuspended || a.Details["sign_in_event_id"] != "e2" {
		t.Fatalf("anomaly = %+v", a)
	}
}
