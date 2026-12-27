package auth

import (
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sync"
	"time"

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

const IAPAssertionHeader = "X-Goog-IAP-JWT-Assertion"

var errKeysUnavailable = errors.New("IAP signing keys unavailable")

// NewTokenValidator return instance of jwtTokenValidator
func NewTokenValidator(keyForToken string, audience string) (TokenValidator, error) {
	publicKeys, err := fetchPublicKeys(context.Background())
	if err != nil {
		return nil, err
	}

	return &jwtTokenValidator{
		publicKeys: publicKeys, keyForToken: keyForToken, appJWTAudience: audience,
		expires: time.Now().Add(30 * time.Minute),
	}, nil
}

// jwtTokenValidator validates Jwt tokens
type jwtTokenValidator struct {
	keyForToken    string
	appJWTAudience string
	mu             sync.Mutex
	publicKeys     map[string]*ecdsa.PublicKey
	expires        time.Time
	nextRefresh    time.Time
}

// ValidateRequest checks the validity of the claims in the request.
func (t *jwtTokenValidator) ValidateRequest(req *http.Request) error {
	_, err := t.validateClaims(req)
	return err
}

func (t *jwtTokenValidator) validateClaims(req *http.Request) (*tokenClaims, error) {
	_, span := otel.Tracer("").Start(req.Context(), "jwtTokenValidator.ValidateRequest")
	defer span.End()

	tokens := req.Header.Values(t.keyForToken)
	if len(tokens) != 1 || tokens[0] == "" {
		return nil, errors.New("expected a single IAP assertion")
	}

	claims := &tokenClaims{}
	_, err := jwt.ParseWithClaims(tokens[0], claims, func(token *jwt.Token) (any, error) {
		if token.Method != jwt.SigningMethodES256 {
			return nil, errors.New("invalid IAP signing algorithm")
		}
		id, _ := token.Header[keyIDClaim].(string)
		if id == "" {
			return nil, errors.New("missing IAP key ID")
		}
		return t.signingKey(req.Context(), id)
	},
		jwt.WithValidMethods([]string{jwt.SigningMethodES256.Alg()}),
		jwt.WithIssuer(issuerClaim),
		jwt.WithAudience(t.appJWTAudience),
		jwt.WithIssuedAt(),
	)
	if err != nil {
		return nil, err
	}
	return claims, nil
}

// Refresh on rotation as well as expiry. Throttle misses so arbitrary key IDs
// cannot force one outbound request per assertion. Never trust a stale key set.
func (t *jwtTokenValidator) signingKey(ctx context.Context, id string) (*ecdsa.PublicKey, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := time.Now()
	if (t.publicKeys[id] == nil || !now.Before(t.expires)) && !now.Before(t.nextRefresh) {
		t.nextRefresh = now.Add(30 * time.Second)
		keys, err := fetchPublicKeys(ctx)
		if err != nil {
			return nil, errKeysUnavailable
		}
		t.publicKeys, t.expires = keys, now.Add(30*time.Minute)
	}
	if !now.Before(t.expires) {
		return nil, errKeysUnavailable
	}
	if key := t.publicKeys[id]; key != nil {
		return key, nil
	}
	return nil, errors.New("unknown IAP key ID")
}

func fetchPublicKeys(ctx context.Context) (map[string]*ecdsa.PublicKey, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, publicKeysURL, nil)
	if err != nil {
		return nil, err
	}
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer r.Body.Close()
	var skeys map[string]string
	if r.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&skeys) != nil || len(skeys) == 0 {
		return nil, errKeysUnavailable
	}
	keys := make(map[string]*ecdsa.PublicKey, len(skeys))
	for id, pem := range skeys {
		key, err := jwt.ParseECPublicKeyFromPEM([]byte(pem))
		if err != nil {
			return nil, errKeysUnavailable
		}
		keys[id] = key
	}
	return keys, nil
}

// tokenClaims includes the email signed by IAP alongside the standard claims.
type tokenClaims struct {
	jwt.RegisteredClaims
	Email string `json:"email,omitempty"`
}
