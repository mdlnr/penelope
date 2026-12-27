package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/ottogroup/penelope/pkg/config"
	"github.com/ottogroup/penelope/pkg/provider"
)

// NewIAPMiddleware requires the same IAP verifier used by the app. It has no
// development bypass and looks up permissions anew on every stateless request.
func NewIAPMiddleware(validator TokenValidator, principals provider.PrincipalProvider) (func(http.Handler) http.Handler, error) {
	v, ok := validator.(*jwtTokenValidator)
	if !ok || v == nil || !strings.EqualFold(v.keyForToken, IAPAssertionHeader) ||
		strings.TrimSpace(v.appJWTAudience) == "" || config.DevMode.GetBoolOrDefault(false) ||
		config.SetTestUser.Exist() || !config.CompanyDomains.Exist() || principals == nil {
		return nil, errors.New("MCP requires IAP assertions, an audience, company domains and a principal provider without authentication overrides")
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, err := v.validateClaims(r)
			switch {
			case errors.Is(err, errKeysUnavailable):
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			case err != nil || claims.IssuedAt == nil || claims.ExpiresAt == nil ||
				claims.ExpiresAt.Sub(claims.IssuedAt.Time) > 11*time.Minute || len(claims.Audience) != 1:
				w.WriteHeader(http.StatusUnauthorized)
				return
			}

			email := strings.ToLower(claims.Email)
			if strings.Count(email, "@") != 1 || strings.HasPrefix(email, "@") || !validateUser(email) {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			p, err := principals.GetPrincipalForEmail(r.Context(), email)
			if err != nil && !errors.Is(err, provider.ErrPrincipalNotFound) {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			if err != nil || p == nil || !strings.EqualFold(p.User.Email, email) {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			ctx := context.WithValue(r.Context(), CtxPrincipalKey, p)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}, nil
}
