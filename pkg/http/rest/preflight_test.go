package rest

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ottogroup/penelope/pkg/http/auth"
	"github.com/stretchr/testify/require"
)

func TestAPIPreflightAllowsConfiguredHeadersWithoutDispatch(t *testing.T) {
	t.Setenv("CORS_ALLOWED_ORIGIN", "https://ui.example")
	t.Setenv("CORS_ALLOWED_METHODS", "GET, POST, PATCH, OPTIONS")
	t.Setenv("CORS_ALLOWED_HEADERS", "Authorization, Content-Type")
	middleware, err := auth.NewAuthenticationMiddleware(auth.NewEmptyTokenValidator(), &emptyPrincipalRetriever{})
	require.NoError(t, err)
	router := createRouter(NewAPIArgs{AuthMiddleware: middleware, ProcessorBuilder: createBuilder(nil, nil, nil, nil)}, func(string) { t.Fatal("preflight executed a task") })
	request := func(method, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("Origin", "https://ui.example")
		if method == http.MethodOptions {
			req.Header.Set("Access-Control-Request-Method", "PATCH")
			req.Header.Set("Access-Control-Request-Headers", "authorization,content-type")
		}
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		return res
	}
	for _, path := range []string{"/api/backups", "/api/backups/id", "/api/trashcans/id/clean_up"} {
		res := request(http.MethodOptions, path)
		require.Equal(t, http.StatusOK, res.Code, path)
		require.Empty(t, res.Body.String())
		require.Equal(t, "https://ui.example", res.Header().Get("Access-Control-Allow-Origin"))
		require.Equal(t, "GET, POST, PATCH, OPTIONS", res.Header().Get("Access-Control-Allow-Methods"))
		require.Equal(t, "Authorization, Content-Type", res.Header().Get("Access-Control-Allow-Headers"))
	}
	require.Equal(t, http.StatusUnauthorized, request(http.MethodPatch, "/api/backups").Code)
	require.Equal(t, http.StatusMethodNotAllowed, request(http.MethodDelete, "/api/backups").Code)
	require.Equal(t, http.StatusMethodNotAllowed, request(http.MethodOptions, "/api/tasks/run_new_jobs").Code)
	require.Equal(t, http.StatusNotImplemented, request(http.MethodOptions, "/api/missing").Code)
}
