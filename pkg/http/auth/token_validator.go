package auth

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/golang-jwt/jwt/v5"
	"go.opentelemetry.io/otel"
)

// tokenValidator  defines operations for JWT token validation
type TokenValidator interface {
	ValidateRequest(req *http.Request) error
}

// NewEmptyTokenValidator return instance of jwtTokenValidator
func NewEmptyTokenValidator() TokenValidator {
	return &voidTokenValidator{}
}

// voidTokenValidator handle JWT token validation
type voidTokenValidator struct {
}

// ValidateRequest check http request
func (voidTokenValidator) ValidateRequest(_ *http.Request) error {
	return nil
}

const (
	publicKeysURL = "https://www.gstatic.com/iap/verify/public_key"
	keyIDClaim    = "kid"
	issuerClaim   = "https://cloud.google.com/iap"
)

type publicKey []byte

// NewTokenValidator return instance of jwtTokenValidator
func NewTokenValidator(keyForToken string, audience string) (TokenValidator, error) {
	publicKeys, err := fetchPublicKeys()
	if err != nil {
		return nil, err
	}

	return &jwtTokenValidator{publicKeys, keyForToken, audience}, nil
}

// jwtTokenValidator validates Jwt tokens
type jwtTokenValidator struct {
	publicKeys     map[string]publicKey
	keyForToken    string
	appJWTAudience string
}

// ValidateRequest checks the validity of the claims in the request.
func (t *jwtTokenValidator) ValidateRequest(req *http.Request) error {
	_, span := otel.Tracer("").Start(req.Context(), "jwtTokenValidator.ValidateRequest")
	defer span.End()

	token := req.Header.Get(t.keyForToken)
	if len(token) == 0 {
		return fmt.Errorf("jwtTokenValidator: token not found in request header %s", t.keyForToken)
	}

	_, err := jwt.ParseWithClaims(token, &jwt.RegisteredClaims{}, t.tokenKey,
		jwt.WithValidMethods([]string{jwt.SigningMethodES256.Alg()}),
		jwt.WithIssuer(issuerClaim),
		jwt.WithAudience(t.appJWTAudience),
		jwt.WithIssuedAt(),
	)
	return err
}

// FetchPublicKeys downloads and decodes all public keys from Google.
func fetchPublicKeys() (map[string]publicKey, error) {
	r, err := http.Get(publicKeysURL)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	return decodePublicKeys(r.Body)
}

// DecodePublicKeys decodes all public keys from the given Reader.
func decodePublicKeys(r io.Reader) (map[string]publicKey, error) {
	var skeys map[string]string
	if err := json.NewDecoder(r).Decode(&skeys); err != nil {
		return nil, err
	}
	bkeys := make(map[string]publicKey)
	for k, v := range skeys {
		if len(v) != 0 {
			bkeys[k] = []byte(v)
		}
	}
	return bkeys, nil
}

func (t *jwtTokenValidator) tokenKey(token *jwt.Token) (any, error) {
	keyID, _ := token.Header[keyIDClaim].(string)
	key := t.publicKeys[keyID]
	if len(key) == 0 {
		return nil, fmt.Errorf("no public key for %q", keyID)
	}
	parsedKey, err := jwt.ParseECPublicKeyFromPEM(key)
	if err != nil {
		return nil, fmt.Errorf("failed to parse key: %v", err)
	}
	return parsedKey, nil
}
