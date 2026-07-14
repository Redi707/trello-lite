package middleware

import (
	"net/http"
)

// CSRF returns a middleware that validates the double-submit CSRF token on mutating requests.
func CSRF() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			method := r.Method
			
			// Only validate mutating HTTP requests
			if method == http.MethodPost || method == http.MethodPut || method == http.MethodDelete || method == http.MethodPatch {
				// Bypass CSRF for direct api/v1/users registration and login since they don't use cookie authentication (and login establishes the CSRF token)
				path := r.URL.Path
				if path == "/api/v1/users/register" || path == "/api/v1/users/login" || path == "/login" || path == "/register" {
					next.ServeHTTP(w, r)
					return
				}

				csrfCookie, err := r.Cookie("trello_csrf")
				if err != nil || csrfCookie.Value == "" {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusForbidden)
					w.Write([]byte(`{"error": "Forbidden: missing CSRF cookie"}`))
					return
				}

				csrfHeader := r.Header.Get("X-CSRF-Token")
				if csrfHeader == "" || csrfHeader != csrfCookie.Value {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusForbidden)
					w.Write([]byte(`{"error": "Forbidden: invalid or mismatched CSRF token"}`))
					return
				}
			}

			next.ServeHTTP(w, r)
		})
	}
}
