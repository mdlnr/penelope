package main

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jarcoal/httpmock"
	"github.com/stretchr/testify/require"
	"github.com/zalando/go-keyring"
	"golang.org/x/oauth2"
	"google.golang.org/api/idtoken"
)

func TestCallback(t *testing.T) {
	codes := make(chan string, 1)
	h := callback("127.0.0.1:8081", "test-state", codes)
	for _, path := range []string{"http://other.example.org/callback?state=test-state&code=x",
		"http://127.0.0.1:8081/callback?state=bad&code=x",
		"http://127.0.0.1:8081/callback?state=test-state&state=something&code=x"} {
		w := httptest.NewRecorder()
		h(w, httptest.NewRequest("GET", path, nil))
		require.Equal(t, 400, w.Code)
	}
	require.Empty(t, codes)
}

// The only requests outside the mocked Google endpoints are the one-time
// loopback redirect. The OS keyring is replaced with an in-memory store.
func TestDesktopLoginAndRenewal(t *testing.T) {
	keyring.MockInit()
	t.Cleanup(keyring.MockRestore)
	httpmock.Activate()
	t.Cleanup(httpmock.DeactivateAndReset)
	s := settings{Domain: "example.org"}
	s.Installed.ID, s.Installed.Secret = "test.apps.googleusercontent.com", "desktop-fixture"
	private, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	encode := base64.RawURLEncoding.EncodeToString
	httpmock.RegisterResponder("GET", "https://www.googleapis.com/oauth2/v3/certs", httpmock.NewJsonResponderOrPanic(200,
		map[string]any{"keys": []map[string]string{{"kid": "sample", "kty": "RSA", "alg": "RS256", "n": encode(private.N.Bytes()), "e": encode(big.NewInt(int64(private.E)).Bytes())}}}))
	var challenge, nonce string
	issued := 0
	httpmock.RegisterResponder("POST", "https://oauth2.googleapis.com/token", func(r *http.Request) (*http.Response, error) {
		require.NoError(t, r.ParseForm())
		require.Equal(t, s.Installed.ID, r.Form.Get("client_id"))
		require.Equal(t, s.Installed.Secret, r.Form.Get("client_secret"))
		claims := jwt.MapClaims{"sub": "user", "email": "user@example.org", "hd": s.Domain, "email_verified": true,
			"iss": "https://accounts.google.com", "aud": s.Installed.ID, "iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix()}
		if issued == 0 {
			require.Equal(t, "authorization_code", r.Form.Get("grant_type"))
			require.Equal(t, "test-code", r.Form.Get("code"))
			require.Equal(t, challenge, oauth2.S256ChallengeFromVerifier(r.Form.Get("code_verifier")))
			claims["nonce"] = nonce
		} else {
			require.Equal(t, "refresh_token", r.Form.Get("grant_type"))
			require.Equal(t, fmt.Sprint("offline-", issued), r.Form.Get("refresh_token"))
		}
		issued++
		claims["jti"] = fmt.Sprint(issued)
		token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
		token.Header["kid"] = "sample"
		raw, err := token.SignedString(private)
		require.NoError(t, err)
		return httpmock.NewJsonResponse(200, map[string]any{"id_token": raw, "access_token": "unused-access-token", "refresh_token": fmt.Sprint("offline-", issued), "expires_in": 3600})
	})
	ctx := t.Context()
	err = s.login(ctx, func(link string) error {
		u, err := url.Parse(link)
		require.NoError(t, err)
		require.Equal(t, "accounts.google.com", u.Host)
		q := u.Query()
		require.Equal(t, "offline", q.Get("access_type"))
		require.Equal(t, "S256", q.Get("code_challenge_method"))
		require.Equal(t, "openid https://www.googleapis.com/auth/userinfo.email", q.Get("scope"))
		challenge, nonce = q.Get("code_challenge"), q.Get("nonce")
		require.NotEmpty(t, challenge)
		require.NotEmpty(t, nonce)
		require.NotEmpty(t, q.Get("state"))
		require.True(t, strings.HasPrefix(q.Get("redirect_uri"), "http://127.0.0.1:"))
		client := http.Client{Transport: &http.Transport{}, Timeout: 3 * time.Second}
		res, err := client.Get(q.Get("redirect_uri") + "?code=test-code&state=" + url.QueryEscape(q.Get("state")))
		require.NoError(t, err)
		defer res.Body.Close()
		require.Equal(t, 200, res.StatusCode)
		return nil
	})
	require.NoError(t, err)

	reader, writer, err := os.Pipe()
	require.NoError(t, err)
	orig := os.Stdout
	os.Stdout = writer
	err = s.command(ctx, []string{"headers"})
	os.Stdout = orig
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	data, err := io.ReadAll(reader)
	require.NoError(t, err)
	require.NoError(t, reader.Close())
	require.NotContains(t, string(data), "unused-access-token")
	require.NotContains(t, string(data), "offline-")
	var headers map[string]string
	require.NoError(t, json.Unmarshal(data, &headers))
	require.Len(t, headers, 1)
	require.True(t, strings.HasPrefix(headers["Authorization"], "Bearer ey"))
	next, err := s.renew(ctx)
	require.NoError(t, err)
	require.NotEqual(t, headers["Authorization"], "Bearer "+next)
	require.Equal(t, 3, issued)

	if runtime.GOOS != "windows" {
		dir := t.TempDir()
		path := filepath.Join(dir, "client")
		require.NoError(t, os.WriteFile(path, []byte(`#!/bin/sh
[ "$#" = 1 ] && [ "$1" = "--standalone" ] || exit 1
case "$PENELOPE_IAP_ID_TOKEN" in
  ey*) exit 0 ;;
  *) exit 2 ;;
esac
`), 0700))
		s.Launchers = map[string]string{"opencode": path}
		t.Setenv(tokenEnv, "unchanged")
		require.NoError(t, s.command(ctx, []string{"launch", "opencode"}))
		require.Equal(t, "unchanged", os.Getenv(tokenEnv))
	}
	require.NoError(t, s.command(ctx, []string{"logout"}))
	_, err = s.renew(ctx)
	require.Error(t, err)
}

func TestWrongAccountAndLauncher(t *testing.T) {
	s := settings{Domain: "example.org", Launchers: map[string]string{"opencode": "untrusted-relative-path"}}
	s.Installed.ID = "test.apps.googleusercontent.com"
	claims := &idtoken.Payload{Issuer: "https://accounts.google.com", Audience: s.Installed.ID, Subject: "user", Expires: time.Now().Add(time.Hour).Unix(),
		Claims: map[string]any{"nonce": "one", "email": "user@example.org", "hd": s.Domain, "email_verified": true}}
	require.True(t, s.validClaims(claims, "one"))
	require.False(t, s.validClaims(claims, "two"))
	claims.Claims["hd"] = "different.org"
	require.False(t, s.validClaims(claims, "one"))
	_, err := s.launch("opencode")
	require.Error(t, err)
	_, err = s.launch("/bin/sh")
	require.Error(t, err)
}
