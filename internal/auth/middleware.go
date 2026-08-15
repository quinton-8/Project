package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"
)

type contextKey string

const ClaimsContextKey contextKey = "auth_claims"

// GetClaims extracts AuthClaims from context if available
func GetClaims(ctx context.Context) (*AuthClaims, bool) {
	claims, ok := ctx.Value(ClaimsContextKey).(*AuthClaims)
	return claims, ok && claims != nil
}

// SetClaims injects claims into context (used in tests or middleware)
func SetClaims(ctx context.Context, claims *AuthClaims) context.Context {
	return context.WithValue(ctx, ClaimsContextKey, claims)
}

// AuthMiddleware extracts Bearer token, validates it, and injects claims into request context
func AuthMiddleware(jwt *JWTManager) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := r.Header.Get("Authorization")
			if authHeader == "" {
				next.ServeHTTP(w, r)
				return
			}

			parts := strings.SplitN(authHeader, " ", 2)
			if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
				http.Error(w, `{"error":"Malformed authorization header. Expected Bearer <token>"}`, http.StatusUnauthorized)
				return
			}

			claims, err := jwt.VerifyToken(parts[1])
			if err != nil {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusUnauthorized)
				json.NewEncoder(w).Encode(map[string]string{
					"error": "Unauthorized: " + err.Error(),
				})
				return
			}

			ctx := SetClaims(r.Context(), claims)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RequireRole enforces role-based access control on handler functions
func RequireRole(jwt *JWTManager, roles ...string) func(http.HandlerFunc) http.HandlerFunc {
	allowed := make(map[string]bool)
	for _, r := range roles {
		allowed[strings.ToLower(r)] = true
	}

	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			claims, exists := GetClaims(r.Context())
			if !exists {
				// Try parsing from header directly if middleware was bypassed
				authHeader := r.Header.Get("Authorization")
				if authHeader != "" {
					parts := strings.SplitN(authHeader, " ", 2)
					if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
						verified, err := jwt.VerifyToken(parts[1])
						if err == nil {
							claims = verified
							exists = true
						}
					}
				}
			}

			if !exists || claims == nil {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusUnauthorized)
				json.NewEncoder(w).Encode(map[string]string{
					"error": "Authentication required. Please provide a valid Bearer token.",
				})
				return
			}

			if !allowed[strings.ToLower(claims.Role)] && !allowed["*"] {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusForbidden)
				json.NewEncoder(w).Encode(map[string]string{
					"error": "Forbidden: You do not have the required permissions (" + strings.Join(roles, ", ") + ") to access this resource.",
				})
				return
			}

			next(w, r)
		}
	}
}

// RateLimiter protects against brute force and SMS exhaustion attacks
type RateLimiter struct {
	mu          sync.Mutex
	requests    map[string][]time.Time
	limit       int
	window      time.Duration
	cleanTicker *time.Ticker
}

// NewRateLimiter initializes a sliding window rate limiter
func NewRateLimiter(limit int, window time.Duration) *RateLimiter {
	rl := &RateLimiter{
		requests:    make(map[string][]time.Time),
		limit:       limit,
		window:      window,
		cleanTicker: time.NewTicker(5 * time.Minute),
	}

	go func() {
		for range rl.cleanTicker.C {
			rl.cleanup()
		}
	}()

	return rl
}

func (rl *RateLimiter) cleanup() {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	cutoff := time.Now().Add(-rl.window)
	for key, times := range rl.requests {
		var valid []time.Time
		for _, t := range times {
			if t.After(cutoff) {
				valid = append(valid, t)
			}
		}
		if len(valid) == 0 {
			delete(rl.requests, key)
		} else {
			rl.requests[key] = valid
		}
	}
}

// Allow checks if request is within allowed limits
func (rl *RateLimiter) Allow(key string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := time.Now()
	cutoff := now.Add(-rl.window)

	var recent []time.Time
	for _, t := range rl.requests[key] {
		if t.After(cutoff) {
			recent = append(recent, t)
		}
	}

	if len(recent) >= rl.limit {
		return false
	}

	recent = append(recent, now)
	rl.requests[key] = recent
	return true
}

// LimitHandler wraps a handler with rate limiting and security headers
func (rl *RateLimiter) LimitHandler(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Apply security headers conforming to Kenya DPA 2019 standards
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains")
		w.Header().Set("Content-Security-Policy", "default-src 'self'")

		// Extract IP or client identifier
		ip := r.RemoteAddr
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			ip = strings.Split(xff, ",")[0]
		}

		if !rl.Allow(ip) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusTooManyRequests)
			json.NewEncoder(w).Encode(map[string]string{
				"error": "Rate limit exceeded. Please wait a moment before trying again.",
			})
			return
		}

		next(w, r)
	}
}
