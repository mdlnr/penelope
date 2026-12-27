package cmd

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jarcoal/httpmock"
	"github.com/ottogroup/penelope/pkg/http/auth"
	"github.com/ottogroup/penelope/pkg/http/auth/model"
	"github.com/ottogroup/penelope/pkg/secret"
	"github.com/stretchr/testify/require"
)

type noPrincipals struct{}

func (noPrincipals) GetPrincipalForEmail(context.Context, string) (*model.Principal, error) {
	panic("anonymous requests must not reach the provider")
}

func TestMCPRoute(t *testing.T) {
	const host = "backups.example.org"
	api := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	check := func(handler http.Handler, path string, want int) {
		t.Helper()
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest("POST", "https://"+host+path, nil))
		require.Equal(t, want, w.Code, path)
	}
	t.Setenv("PENELOPE_MCP_ENABLED", "false")
	disabled, err := appHandler(api, nil, AppStartArguments{})
	require.NoError(t, err)
	check(disabled, "/mcp", 404)
	check(disabled, "/api/backups", 418)
	check(disabled, "/_ah/health", 418)
	t.Setenv("PENELOPE_MCP_ENABLED", "true")
	t.Setenv("PENELOPE_MCP_HOST", host)
	t.Setenv("POSTGRES_DEBUG_QUERIES", "false")
	t.Setenv("POSTGRES_SOCKET", "")
	t.Setenv("POSTGRES_USER", "unused")
	t.Setenv("POSTGRES_PASSWORD", "unused")
	t.Setenv("POSTGRES_HOST", "unused.invalid")
	t.Setenv("POSTGRES_DB", "unused")
	t.Setenv("TOKEN_HEADER_KEY", auth.IAPAssertionHeader)
	t.Setenv("APP_JWT_AUDIENCE", "/projects/123/apps/fixture-project")
	t.Setenv("SET_TEST_USER", "")
	t.Setenv("DEV_MODE", "false")
	t.Setenv("COMPANY_DOMAINS", "example.org")
	args := AppStartArguments{SecretProvider: secret.NewEnvSecretProvider(), PrincipalProvider: noPrincipals{}}
	_, err = appHandler(api, auth.NewEmptyTokenValidator(), args)
	require.Error(t, err)
	httpmock.Activate()
	t.Cleanup(httpmock.DeactivateAndReset)
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	der, err := x509.MarshalPKIXPublicKey(k.Public())
	require.NoError(t, err)
	key := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
	httpmock.RegisterResponder("GET", "https://www.gstatic.com/iap/verify/public_key",
		httpmock.NewJsonResponderOrPanic(200, map[string]string{"fixture": key}))
	v, err := newTokenValidator()
	require.NoError(t, err)
	enabled, err := appHandler(api, v, args)
	require.NoError(t, err)
	check(enabled, "/mcp", 401)
	check(enabled, "/mcp/", 418)
	check(enabled, "/api/tasks/check_jobs_status", 418)
	check(enabled, "/_ah/health", 418)
	t.Setenv("PENELOPE_MCP_HOST", "*.example.org")
	_, err = appHandler(api, v, args)
	require.Error(t, err)
}
