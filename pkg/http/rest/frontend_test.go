package rest

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/ottogroup/penelope/pkg/http/auth"
	"github.com/stretchr/testify/require"
)

func TestFrontendHistoryAndViteAssets(t *testing.T) {
	// CI runs this test on a fresh pnpm build. A small bundle keeps go test
	// independent of Node.js for backend developers.
	dir := os.Getenv("PENELOPE_TEST_UI_DIR")
	if dir == "" {
		dir = t.TempDir()
		require.NoError(t, os.Mkdir(filepath.Join(dir, "assets"), 0755))
		for name, body := range map[string]string{
			"index.html":         `<script type="module" src="/assets/app-abc.js"></script><link rel="stylesheet" href="/assets/app-abc.css"><link rel="icon" href="/penelope_48.png">`,
			"assets/app-abc.js":  "console.log('loaded')",
			"assets/app-abc.css": "body { color: black }",
			"penelope_48.png":    "icon",
			".env":               "outside the public bundle",
		} {
			require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(body), 0644))
		}
	}
	t.Setenv("STATIC_FILES_PATH", dir)
	middleware, err := auth.NewAuthenticationMiddleware(auth.NewEmptyTokenValidator(), &emptyPrincipalRetriever{})
	require.NoError(t, err)
	router := createRouter(NewAPIArgs{AuthMiddleware: middleware, ProcessorBuilder: createBuilder(nil, nil, nil, nil)}, func(string) { t.Fatal("unexpected task") })
	request := func(method, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("Accept", "text/html")
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		return res
	}
	root := request(http.MethodGet, "/")
	require.Equal(t, http.StatusOK, root.Code)
	require.Contains(t, root.Header().Get("Content-Type"), "text/html")
	for _, path := range []string{"/login?returnUrl=/", "/health", "/client/route"} {
		res := request(http.MethodGet, path)
		require.Equal(t, http.StatusOK, res.Code)
		require.Equal(t, root.Body.String(), res.Body.String())
	}
	kinds := map[string]bool{}
	for _, match := range regexp.MustCompile(`(?:src|href)="(/[^"]+)"`).FindAllStringSubmatch(root.Body.String(), -1) {
		url := match[1]
		res := request(http.MethodGet, url)
		require.Equal(t, http.StatusOK, res.Code, url)
		require.NotEmpty(t, res.Body.String(), url)
		kind := strings.Split(res.Header().Get("Content-Type"), ";")[0]
		require.NotEqual(t, "text/html", kind, url)
		kinds[kind] = true
		head := request(http.MethodHead, url)
		require.Equal(t, http.StatusOK, head.Code)
		require.Empty(t, head.Body.String())
	}
	require.True(t, kinds["text/javascript"] || kinds["application/javascript"], kinds)
	require.True(t, kinds["text/css"], kinds)
	require.True(t, kinds["image/png"], kinds)
	require.Equal(t, http.StatusNotFound, request(http.MethodGet, "/assets/missing.js").Code)
	require.Equal(t, http.StatusNotFound, request(http.MethodGet, "/assets/").Code)
	for _, p := range []string{"/api/no-such-operation", "/_ah/missing", "/.env", "/app.yaml"} {
		require.Equal(t, http.StatusNotImplemented, request(http.MethodGet, p).Code, p)
	}
	require.Equal(t, http.StatusUnauthorized, request(http.MethodGet, "/api/backups").Code)
	require.Equal(t, http.StatusUnauthorized, request(http.MethodGet, "/api/backups/health").Code)
	require.Equal(t, http.StatusNotImplemented, request(http.MethodPost, "/login").Code)
}
