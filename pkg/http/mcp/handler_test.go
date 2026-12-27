package mcp

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jarcoal/httpmock"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/ottogroup/penelope/pkg/http/auth"
	"github.com/ottogroup/penelope/pkg/http/auth/model"
	"github.com/ottogroup/penelope/pkg/provider"
	"github.com/ottogroup/penelope/pkg/repository"
	"github.com/stretchr/testify/require"
)

const (
	host      = "penelope.example.org"
	project   = "sales-prod"
	email     = "viewer@example.org"
	audience  = "/projects/123/apps/penelope-test"
	keyURL    = "https://www.gstatic.com/iap/verify/public_key"
	discovery = `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`
)

type identity struct {
	project string
	err     error
}

func (p *identity) GetPrincipalForEmail(_ context.Context, address string) (*model.Principal, error) {
	if address != email {
		return nil, provider.ErrPrincipalNotFound
	}
	if p.err != nil {
		return nil, p.err
	}
	return &model.Principal{User: model.User{Email: address}, RoleBindings: []model.ProjectRoleBinding{{Project: p.project, Role: model.Viewer}}}, nil
}

func key(t *testing.T, kid string) *ecdsa.PrivateKey {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	der, err := x509.MarshalPKIXPublicKey(k.Public())
	require.NoError(t, err)
	encoded := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
	httpmock.RegisterResponder("GET", keyURL, httpmock.NewJsonResponderOrPanic(200, map[string]string{kid: string(encoded)}))
	return k
}

func sign(t *testing.T, private *ecdsa.PrivateKey, kid string, override jwt.MapClaims) string {
	t.Helper()
	now := time.Now()
	claims := jwt.MapClaims{"iss": "https://cloud.google.com/iap", "aud": audience, "email": "Viewer@Example.org", "iat": now.Add(-time.Minute).Unix(), "exp": now.Add(8 * time.Minute).Unix()}
	for name, value := range override {
		claims[name] = value
	}
	token := jwt.NewWithClaims(jwt.SigningMethodES256, claims)
	token.Header["kid"] = kid
	raw, err := token.SignedString(private)
	require.NoError(t, err)
	return raw
}

func fixture(t *testing.T, previews bool, inspect repository.Inspect) (http.Handler, *identity, *ecdsa.PrivateKey) {
	t.Helper()
	t.Setenv("COMPANY_DOMAINS", "example.org,example.com")
	t.Setenv("SET_TEST_USER", "")
	t.Setenv("DEV_MODE", "false")
	httpmock.Activate()
	t.Cleanup(httpmock.DeactivateAndReset)
	k := key(t, "original")
	v, err := auth.NewTokenValidator(auth.IAPAssertionHeader, audience)
	require.NoError(t, err)
	p := &identity{project: project}
	h, err := NewHandler(host, previews, v, p, inspect)
	require.NoError(t, err)
	return h, p, k
}

func request(h http.Handler, token, body string, change ...func(*http.Request)) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "https://"+host+"/mcp", strings.NewReader(body))
	r.Header.Set("Accept", "application/json, text/event-stream")
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("MCP-Protocol-Version", "2025-11-25")
	r.Header.Set("Authorization", "Bearer never-pass-this")
	r.Header.Set("X-Goog-Authenticated-User-Email", email)
	if token != "" {
		r.Header.Set(auth.IAPAssertionHeader, token)
	}
	for _, f := range change {
		f(r)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func call(name, args string) string {
	return `{"jsonrpc":"2.0","id":42,"method":"tools/call","params":{"name":"` + name + `","arguments":` + args + `}}`
}

func TestSignedIAPAndDiscovery(t *testing.T) {
	h, p, k := fixture(t, true, func(ctx context.Context, read func(repository.Inspection) error) error { return read(stubReader{}) })
	token := sign(t, k, "original", nil)
	for _, tc := range []struct {
		body     string
		status   int
		contains string
	}{
		{`{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`, 200, `"penelope"`},
		{`{"jsonrpc":"2.0","method":"notifications/initialized"}`, 202, ""},
		{discovery, 200, "list_recovery_points"},
		{call("list_backups", `{"project":"sales-prod"}`), 200, `"backups":[]`},
		{call("list_backups", `{"project":"other-project"}`), 200, string(unavailable)},
		{call("list_backups", `{"project":"sales-prod","principal":"owner"}`), 200, `"isError":true`},
	} {
		w := request(h, token, tc.body)
		require.Equal(t, tc.status, w.Code, w.Body.String())
		require.Contains(t, w.Body.String(), tc.contains)
		require.Empty(t, w.Header().Get("Mcp-Session-Id"))
		require.Empty(t, w.Header().Get("Access-Control-Allow-Origin"))
		require.Contains(t, w.Header().Get("Cache-Control"), "no-store")
		require.NotContains(t, w.Body.String(), email)
	}
	w := request(h, token, discovery)
	var schema struct {
		Result struct {
			Tools []struct {
				Name         string
				Annotations  struct{ ReadOnlyHint, DestructiveHint, OpenWorldHint bool }
				InputSchema  struct{ Required []string }
				OutputSchema struct{ Properties map[string]any }
			}
		}
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &schema))
	var names []string
	for _, tool := range schema.Result.Tools {
		names = append(names, tool.Name)
		require.True(t, tool.Annotations.ReadOnlyHint)
		require.False(t, tool.Annotations.DestructiveHint)
		require.False(t, tool.Annotations.OpenWorldHint)
		require.NotEmpty(t, tool.InputSchema.Required)
		require.Contains(t, tool.OutputSchema.Properties, "as_of")
	}
	require.ElementsMatch(t, []string{"list_backups", "get_backup", "get_backup_health", "list_recovery_points", "plan_recovery"}, names)

	p.project = "other-project"
	w = request(h, token, call("list_backups", `{"project":"sales-prod"}`))
	require.Contains(t, w.Body.String(), string(unavailable), "a repeated assertion must not retain revoked roles")
	p.err = provider.ErrPrincipalNotFound
	require.Equal(t, 403, request(h, token, discovery).Code)
	p.err = errors.New("sensitive provider message")
	w = request(h, token, discovery)
	require.Equal(t, 503, w.Code)
	require.Empty(t, w.Body.String())
}

type stubReader struct{ repository.Inspection }

func (stubReader) Backups(string, repository.BackupType, repository.BackupStatus, string, int) ([]repository.Backup, error) {
	return nil, nil
}

func TestRejectInvalidIdentityAndOrigin(t *testing.T) {
	h, _, k := fixture(t, false, func(context.Context, func(repository.Inspection) error) error {
		return errors.New("private database data")
	})
	valid := sign(t, k, "original", nil)
	for _, claims := range []jwt.MapClaims{
		{"iss": "untrusted"}, {"aud": "other"}, {"aud": []string{audience, "other"}}, {"iat": nil}, {"exp": nil},
		{"exp": time.Now().Add(-time.Second).Unix()}, {"iat": time.Now().Add(time.Minute).Unix()},
		{"exp": time.Now().Add(time.Hour).Unix()},
	} {
		require.Equal(t, 401, request(h, sign(t, k, "original", claims), discovery).Code)
	}
	require.Equal(t, 401, request(h, "", discovery).Code)
	require.Equal(t, 403, request(h, sign(t, k, "original", jwt.MapClaims{"email": "viewer@example.org.evil"}), discovery).Code)
	require.Equal(t, 401, request(h, valid, discovery, func(r *http.Request) { r.Header.Add(auth.IAPAssertionHeader, valid) }).Code)
	require.Equal(t, 403, request(h, valid, discovery, func(r *http.Request) { r.Host = "other.example.org" }).Code)
	require.Equal(t, 403, request(h, valid, discovery, func(r *http.Request) { r.Header.Set("Origin", "https://evil.example.org") }).Code)
	require.Equal(t, 403, request(h, valid, discovery, func(r *http.Request) { r.Header["Origin"] = []string{"https://" + host, "https://" + host} }).Code)
	require.Equal(t, 413, request(h, valid, strings.Repeat("x", maxBody+1)).Code)
	require.Equal(t, 413, request(h, valid, strings.Repeat("x", maxBody+1), func(r *http.Request) {
		r.ContentLength = -1
	}).Code)
	require.Equal(t, 400, request(h, valid, "["+discovery+"]", func(r *http.Request) {
		r.Header.Del("MCP-Protocol-Version")
	}).Code)
	for _, method := range []string{"GET", "OPTIONS", "DELETE"} {
		w := request(h, valid, discovery, func(r *http.Request) { r.Method = method })
		require.Equal(t, 405, w.Code)
		require.Equal(t, "POST", w.Header().Get("Allow"))
	}
	w := request(h, valid, discovery, func(r *http.Request) { r.Header.Set("Origin", "https://"+host) })
	require.Equal(t, 200, w.Code)
	require.NotContains(t, w.Body.String(), "plan_recovery")
	require.NotContains(t, w.Body.String(), "list_recovery_points")
	w = request(h, valid, call("list_backups", `{"project":"sales-prod"}`))
	require.Contains(t, w.Body.String(), "metadata unavailable")
	require.NotContains(t, w.Body.String(), "private database data")
	rotated := key(t, "rotated")
	require.Equal(t, 401, request(h, sign(t, rotated, "original", nil), discovery).Code)
	require.Equal(t, 200, request(h, sign(t, rotated, "rotated", nil), discovery).Code)
	require.Equal(t, 401, request(h, valid, discovery).Code)
	require.Equal(t, 401, request(h, sign(t, rotated, "unknown", nil), discovery).Code)
	require.Equal(t, 2, httpmock.GetTotalCallCount(), "refresh once and throttle unrecognized key IDs")
}

func TestRejectUnsafeConfiguration(t *testing.T) {
	_, p, _ := fixture(t, false, func(context.Context, func(repository.Inspection) error) error { return nil })
	v, err := auth.NewTokenValidator(auth.IAPAssertionHeader, audience)
	require.NoError(t, err)
	_, err = auth.NewIAPMiddleware(auth.NewEmptyTokenValidator(), p)
	require.Error(t, err)
	for _, name := range []string{"DEV_MODE", "SET_TEST_USER", "COMPANY_DOMAINS"} {
		t.Run(name, func(t *testing.T) {
			value := "true"
			if name == "COMPANY_DOMAINS" {
				value = ""
			}
			t.Setenv(name, value)
			_, err := auth.NewIAPMiddleware(v, p)
			require.Error(t, err)
		})
	}
}

// Exercise the client SDK's negotiated protocol as well as the fixed-version
// JSON fixtures. Route HTTP in memory and inject a synthetic IAP assertion.
type testIAP struct {
	handler http.Handler
	token   string
}

func (iap testIAP) RoundTrip(req *http.Request) (*http.Response, error) {
	r := req.Clone(req.Context())
	r.Host = host
	r.Header.Set(auth.IAPAssertionHeader, iap.token)
	w := httptest.NewRecorder()
	iap.handler.ServeHTTP(w, r)
	return w.Result(), nil
}

func TestStreamableClient(t *testing.T) {
	h, _, k := fixture(t, true, func(ctx context.Context, read func(repository.Inspection) error) error {
		if _, ok := ctx.Deadline(); !ok {
			return errors.New("request deadline missing")
		}
		return read(stubReader{})
	})
	transport := &sdk.StreamableClientTransport{Endpoint: "https://" + host + "/mcp", DisableStandaloneSSE: true, MaxRetries: -1,
		HTTPClient: &http.Client{Transport: testIAP{h, sign(t, k, "original", nil)}}}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	client := sdk.NewClient(&sdk.Implementation{Name: "fixture", Version: "1.0"}, nil)
	session, err := client.Connect(ctx, transport, nil)
	require.NoError(t, err)
	defer session.Close()
	list, err := session.ListTools(ctx, nil)
	require.NoError(t, err)
	require.Len(t, list.Tools, 5)
	got, err := session.CallTool(ctx, &sdk.CallToolParams{Name: "list_backups", Arguments: map[string]any{"project": project}})
	require.NoError(t, err)
	require.False(t, got.IsError, got.Content)
	require.NotNil(t, got.StructuredContent)
}

func TestRateLimitIsPerUser(t *testing.T) {
	var limits userLimits
	for range 20 {
		require.True(t, limits.allow(email))
	}
	require.False(t, limits.allow(email))
	require.True(t, limits.allow("other@example.org"))
}

func TestRequestCancellation(t *testing.T) {
	seen := make(chan context.Context, 1)
	done := make(chan struct{})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	h, _, k := fixture(t, true, func(ctx context.Context, _ func(repository.Inspection) error) error {
		seen <- ctx
		select {
		case <-ctx.Done():
		case <-time.After(2 * time.Second):
		}
		return ctx.Err()
	})
	token := sign(t, k, "original", nil)
	go func() {
		defer close(done)
		request(h, token, call("list_backups", `{"project":"sales-prod"}`), func(r *http.Request) { *r = *r.WithContext(ctx) })
	}()
	select {
	case toolCtx := <-seen:
		deadline, ok := toolCtx.Deadline()
		require.True(t, ok)
		require.LessOrEqual(t, time.Until(deadline), 15*time.Second)
		cancel()
		select {
		case <-toolCtx.Done():
		case <-time.After(time.Second):
			t.Fatal("cancellation did not reach the metadata reader")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("tool never started")
	}
	<-done
}
