package auth

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
)

func TestValidateIAPClaims(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	require.NoError(t, err)
	validator := jwtTokenValidator{
		publicKeys:     map[string]publicKey{"test": pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})},
		keyForToken:    tokenHeaderKey,
		appJWTAudience: "penelope",
	}

	now := time.Now()
	for _, tc := range []struct {
		name   string
		change func(*jwt.RegisteredClaims)
		want   error
	}{
		{"valid", nil, nil},
		{"wrong issuer", func(c *jwt.RegisteredClaims) { c.Issuer = "other" }, jwt.ErrTokenInvalidIssuer},
		{"wrong audience", func(c *jwt.RegisteredClaims) { c.Audience = jwt.ClaimStrings{"other"} }, jwt.ErrTokenInvalidAudience},
		{"missing audience", func(c *jwt.RegisteredClaims) { c.Audience = nil }, jwt.ErrTokenRequiredClaimMissing},
		{"issued in future", func(c *jwt.RegisteredClaims) { c.IssuedAt = jwt.NewNumericDate(now.Add(time.Minute)) }, jwt.ErrTokenUsedBeforeIssued},
		{"expired", func(c *jwt.RegisteredClaims) { c.ExpiresAt = jwt.NewNumericDate(now.Add(-time.Minute)) }, jwt.ErrTokenExpired},
	} {
		t.Run(tc.name, func(t *testing.T) {
			claims := jwt.RegisteredClaims{
				Issuer:    issuerClaim,
				Audience:  jwt.ClaimStrings{"penelope"},
				IssuedAt:  jwt.NewNumericDate(now.Add(-time.Hour)),
				ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour)),
			}
			if tc.change != nil {
				tc.change(&claims)
			}
			token := jwt.NewWithClaims(jwt.SigningMethodES256, claims)
			token.Header[keyIDClaim] = "test"
			signed, err := token.SignedString(key)
			require.NoError(t, err)
			req := httptest.NewRequest("GET", "/", nil)
			req.Header.Set(tokenHeaderKey, signed)
			require.ErrorIs(t, validator.ValidateRequest(req), tc.want)
		})
	}
}
