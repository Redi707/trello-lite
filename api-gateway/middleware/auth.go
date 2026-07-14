package middleware

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/golang-jwt/jwt/v5"
)

// Auth returns a middleware that validates the JWT token from either the trello_session cookie or Authorization header.
// If valid, it forwards the user ID as X-User-ID. If invalid, it redirects/denies.
func Auth(jwtSecret string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Bypass auth for static files and auth pages
			path := r.URL.Path
			if path == "/login" || path == "/register" || strings.HasPrefix(path, "/static/") || strings.HasPrefix(path, "/api/v1/users/") {
				next.ServeHTTP(w, r)
				return
			}

			var tokenString string

			// 1. Try to extract from secure cookie
			cookie, err := r.Cookie("trello_session")
			if err == nil && cookie.Value != "" {
				tokenString = cookie.Value
			}

			// 2. Try to extract from Authorization header (fallback/API compatibility)
			if tokenString == "" {
				authHeader := r.Header.Get("Authorization")
				if authHeader != "" {
					parts := strings.Split(authHeader, " ")
					if len(parts) == 2 && strings.ToLower(parts[0]) == "bearer" {
						tokenString = parts[1]
					}
				}
			}

			if tokenString == "" {
				handleUnauthorized(w, r)
				return
			}

			// Parse and validate JWT
			token, err := jwt.Parse(tokenString, func(t *jwt.Token) (interface{}, error) {
				if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
					return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
				}
				return []byte(jwtSecret), nil
			})

			if err != nil || !token.Valid {
				handleUnauthorized(w, r)
				return
			}

			claims, ok := token.Claims.(jwt.MapClaims)
			if !ok {
				handleUnauthorized(w, r)
				return
			}

			var userID string
			if uVal, found := claims["user_id"]; found {
				userID = parseUserIDClaim(uVal)
			}

			if userID == "" {
				handleUnauthorized(w, r)
				return
			}

			// Add X-User-ID header for downstream microservices
			r.Header.Set("X-User-ID", userID)
			next.ServeHTTP(w, r)
		})
	}
}

func handleUnauthorized(w http.ResponseWriter, r *http.Request) {
	// If it is an HTMX request, return 401 with the redirect trigger header
	if r.Header.Get("HX-Request") == "true" {
		w.Header().Set("HX-Redirect", "/login")
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"error": "Unauthorized"}`))
		return
	}
	
	// Otherwise, perform a standard browser redirect
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func parseUserIDClaim(val interface{}) string {
	switch v := val.(type) {
	case string:
		return v
	case float64:
		return fmt.Sprintf("%.0f", v)
	default:
		return ""
	}
}
