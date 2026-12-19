package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestMCPAuthMetadataAndChallenge(t *testing.T) {
	t.Setenv("MCP_PUBLIC_ORIGIN", "https://api-quan-gia.codelocal.cloud")
	a := &server{}
	protected := httptest.NewRecorder()
	a.protectedMetadata(protected, httptest.NewRequest(http.MethodGet, "https://api-quan-gia.codelocal.cloud/.well-known/oauth-protected-resource/mcp", nil))
	if protected.Code != 200 {
		t.Fatal(protected.Code)
	}
	var resource map[string]any
	if err := json.Unmarshal(protected.Body.Bytes(), &resource); err != nil {
		t.Fatal(err)
	}
	if resource["resource"] != "https://api-quan-gia.codelocal.cloud/mcp" {
		t.Fatal(resource)
	}
	if !strings.Contains(protected.Body.String(), `"offline_access"`) {
		t.Fatal("offline_access missing from resource metadata")
	}
	authServers := resource["authorization_servers"].([]any)
	if len(authServers) != 1 || authServers[0] != "https://api-quan-gia.codelocal.cloud" {
		t.Fatal(authServers)
	}
	metadata := httptest.NewRecorder()
	a.authServerMetadata(metadata, httptest.NewRequest(http.MethodGet, "/.well-known/oauth-authorization-server", nil))
	if metadata.Code != 200 {
		t.Fatal(metadata.Code)
	}
	var auth map[string]any
	if err := json.Unmarshal(metadata.Body.Bytes(), &auth); err != nil {
		t.Fatal(err)
	}
	if auth["issuer"] != "https://api-quan-gia.codelocal.cloud" {
		t.Fatal(auth)
	}
	if auth["authorization_endpoint"] != "https://api-quan-gia.codelocal.cloud/oauth/authorize" {
		t.Fatal(auth)
	}
	if auth["token_endpoint"] != "https://api-quan-gia.codelocal.cloud/oauth/token" {
		t.Fatal(auth)
	}
	if auth["registration_endpoint"] != "https://api-quan-gia.codelocal.cloud/oauth/register" {
		t.Fatal(auth)
	}
	response := httptest.NewRecorder()
	oauthChallenge(response)
	if response.Code != 401 || !strings.Contains(response.Header().Get("WWW-Authenticate"), "oauth-protected-resource/mcp") || !strings.Contains(response.Header().Get("WWW-Authenticate"), oauthOfflineScope) {
		t.Fatal(response.Code, response.Header())
	}
}
func TestMCPAuthRejectsInvalidPKCEAndOpenRedirects(t *testing.T) {
	t.Setenv("MCP_PUBLIC_ORIGIN", "https://api-quan-gia.codelocal.cloud")
	cases := []string{
		"https://evil.example/callback",
		"https://chatgpt.com.evil.test/connector_platform_oauth_redirect",
		"http://chatgpt.com/connector_platform_oauth_redirect",
		"https://chatgpt.com/connector/oauth/1234?goto=https://evil.example",
		"https://chatgpt.com/connector/oauth/../bad",
	}
	for _, uri := range cases {
		if oauthRedirectAllowed(uri) {
			t.Errorf("accepted evil redirect %s", uri)
		}
	}
	if !oauthRedirectAllowed("https://chatgpt.com/connector_platform_oauth_redirect") {
		t.Fatal("stable callback denied")
	}
	if !oauthRedirectAllowed("https://chatgpt.com/connector/oauth/abC123-_9") {
		t.Fatal("scoped callback denied")
	}
	if oauthValidScope("finance:write") || !oauthValidScope("finance:read finance:write") || oauthValidScope("finance:read finance:read") {
		t.Fatal("unexpected scope granted")
	}
	if !oauthValidScope("finance:read offline_access") {
		t.Fatal("offline access read-only scope missing")
	}
	verifier := "0123456789abcdefghijklmnopqrstuvwxyz-_ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	digest := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(digest[:])
	if !oauthPKCE(verifier, challenge) || oauthPKCE(verifier+"x", challenge) || oauthPKCE("short", challenge) {
		t.Fatal("PKCE validation failed")
	}
	a := &server{}
	q := url.Values{"client_id": {"unknown"}, "redirect_uri": {"https://evil.example"},
		"response_type": {"code"}, "resource": {oauthResource()}, "scope": {"finance:read"},
		"state": {"state-sufficient-length"}, "code_challenge_method": {"S256"}, "code_challenge": {challenge}}
	w := httptest.NewRecorder()
	a.oauthAuthorize(w, httptest.NewRequest("GET", "/oauth/authorize?"+q.Encode(), nil))
	if w.Code != 400 {
		t.Fatal("unsafe authorization accepted", w.Code)
	}
}
func TestMCPAuthFailsClosedWithoutConfiguredOrigin(t *testing.T) {
	t.Setenv("MCP_PUBLIC_ORIGIN", "")
	w := httptest.NewRecorder()
	(&server{}).protectedMetadata(w, httptest.NewRequest("GET", "/.well-known/oauth-protected-resource", nil))
	if w.Code != 503 {
		t.Fatal(w.Code)
	}
	if oauthOrigin() != "" {
		t.Fatal("unconfigured issuer not empty")
	}
	for _, bad := range []string{"http://api.example.com", "https://a.example/mcp", "https://evil.com?query=1"} {
		t.Setenv("MCP_PUBLIC_ORIGIN", bad)
		if oauthOrigin() != "" {
			t.Fatal("unsafe issuer", bad)
		}
	}
}

func TestOAuthDirectNavigationExplainsConnection(t *testing.T) {
	t.Setenv("MCP_PUBLIC_ORIGIN", "https://api-quan-gia.codelocal.cloud")
	a := &server{}
	for _, accept := range []string{"text/html", "application/json"} {
		r := httptest.NewRequest(http.MethodGet, "/oauth/authorize", nil)
		r.Header.Set("Accept", accept)
		w := httptest.NewRecorder()
		a.oauthAuthorize(w, r)
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "missing_client_or_invalid_redirect") {
			t.Fatal(w.Code, w.Body.String())
		}
		if accept == "text/html" && (!strings.Contains(w.Body.String(), oauthResource()) || strings.Contains(w.Body.String(), "name=\"password\"")) {
			t.Fatal("invalid navigation must not solicit credentials")
		}
	}
}

func TestOAuthErrorCallbackIncludesIssuerAndState(t *testing.T) {
	t.Setenv("MCP_PUBLIC_ORIGIN", "https://api-quan-gia.codelocal.cloud")
	callback := "https://chatgpt.com/connector_platform_oauth_redirect"
	r := httptest.NewRequest(http.MethodGet, "/oauth/authorize", nil)
	w := httptest.NewRecorder()
	oauthRedirectError(w, r, callback, "state-sufficient-length", "invalid_scope", "unsupported_scope")
	target, err := url.Parse(w.Header().Get("Location"))
	if err != nil || w.Code != http.StatusSeeOther || target.Host != "chatgpt.com" {
		t.Fatal(w.Code, err)
	}
	q := target.Query()
	if q.Get("iss") != oauthOrigin() || q.Get("state") != "state-sufficient-length" || q.Get("error") != "invalid_scope" || q.Get("code") != "" {
		t.Fatal("incorrect error callback")
	}
}

func TestOAuthConsentRejectsMissingSessionAndConsent(t *testing.T) {
	t.Setenv("MCP_PUBLIC_ORIGIN", "https://api-quan-gia.codelocal.cloud")
	a := &server{}
	for _, tc := range []struct{ form, reason string }{
		{"request_id=invalid&consent=yes", "missing_or_invalid_consent_session"},
		{"request_id=" + strings.Repeat("a", 43), "consent_required"},
	} {
		r := httptest.NewRequest(http.MethodPost, "/oauth/authorize", strings.NewReader(tc.form))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		a.oauthAuthorize(w, r)
		if w.Code != 400 || !strings.Contains(w.Body.String(), tc.reason) {
			t.Fatal(w.Code, w.Body.String())
		}
	}
}

func TestConsentScopeRequiresExplicitOptIn(t *testing.T) {
	for _, tc := range []struct{ requested, choice, want string }{
		{oauthReadScope, "", oauthReadScope},
		{oauthReadScope, "no", oauthReadScope},
		{oauthReadScope, "yes", oauthReadScope + " " + oauthWriteScope},
		{oauthReadScope + " " + oauthOfflineScope, "yes", oauthReadScope + " " + oauthOfflineScope + " " + oauthWriteScope},
		{oauthReadScope + " " + oauthWriteScope, "yes", oauthReadScope + " " + oauthWriteScope},
	} {
		if got := oauthConsentScope(tc.requested, tc.choice); got != tc.want {
			t.Fatal(got, tc.want)
		}
	}
	w := httptest.NewRecorder()
	oauthHTML(w, "synthetic-request-id", "", oauthReadScope)
	if !strings.Contains(w.Body.String(), `name="grant_write" value="yes"`) || strings.Contains(w.Body.String(), `name="grant_write" value="yes" checked`) {
		t.Fatal("missing or preselected optional write consent")
	}
}
func TestToolOAuthSecuritySchemes(t *testing.T) {
	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	(&server{}).mcp(w, r, session{scope: oauthReadScope})
	var reply struct {
		Result struct {
			Tools []struct {
				Name, Title     string
				Annotations     struct{ ReadOnlyHint *bool }
				SecuritySchemes []struct {
					Type   string
					Scopes []string
				}
				Meta map[string]json.RawMessage `json:"_meta"`
			}
		}
	}
	if err := json.Unmarshal(w.Body.Bytes(), &reply); err != nil {
		t.Fatal(err)
	}
	if len(reply.Result.Tools) != 53 || reply.Result.Tools[48].Name != "query_spending" {
		t.Fatal(len(reply.Result.Tools))
	}
	for _, tool := range reply.Result.Tools {
		if tool.Title == "" || tool.Annotations.ReadOnlyHint == nil || (!isMCPExtra(tool.Name) && !isReminderTool(tool.Name) && !*tool.Annotations.ReadOnlyHint) {
			t.Fatal(tool.Name, "missing title or incorrect read annotation")
		}
		if len(tool.SecuritySchemes) != 1 || tool.SecuritySchemes[0].Type != "oauth2" || len(tool.Meta["securitySchemes"]) == 0 {
			t.Fatal(tool.Name, "missing auth metadata")
		}
		scopes := strings.Join(tool.SecuritySchemes[0].Scopes, " ")
		if oauthHasScope(scopes, oauthReminderScope) != (strings.HasSuffix(tool.Name, "_personal_reminder") || tool.Name == "list_personal_reminders") {
			t.Fatal(tool.Name, scopes)
		}
		if !oauthHasScope(scopes, oauthReadScope) || oauthHasScope(scopes, oauthWriteScope) != (isMCPExtra(tool.Name) && tool.Name != "estimate_installment_interest") {
			t.Fatal(tool.Name, scopes)
		}
	}
}
func TestExplicitOfflineConsent(t *testing.T) {
	for _, tc := range []struct{ scope, choice, want string }{{"finance:read", "", "finance:read"}, {"finance:read", "yes", "finance:read offline_access"}, {"finance:read finance:write", "yes", "finance:read finance:write offline_access"}, {"finance:read offline_access", "yes", "finance:read offline_access"}} {
		if got := oauthConsentOffline(tc.scope, tc.choice); got != tc.want {
			t.Fatal(got, tc.want)
		}
	}
	w := httptest.NewRecorder()
	oauthHTML(w, "synthetic-request-id", "", "finance:read finance:write")
	if !strings.Contains(w.Body.String(), `name="grant_offline" value="yes"`) || strings.Contains(w.Body.String(), `name="grant_offline" value="yes" checked`) {
		t.Fatal("missing or preselected offline consent")
	}
}
