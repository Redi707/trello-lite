package main

import (
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"

	"github.com/go-chi/chi/v5"
	chiMiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/user/trello-lite/api-gateway/middleware"
)

func main() {
	port := getEnv("PORT", "8080")
	userServiceURL := getEnv("USER_SERVICE_URL", "http://localhost:8081")
	boardServiceURL := getEnv("BOARD_SERVICE_URL", "http://localhost:8082")
	webServiceURL := getEnv("WEB_SERVICE_URL", "http://localhost:8083")
	notificationServiceURL := getEnv("NOTIFICATION_SERVICE_URL", "http://localhost:8084")
	jwtSecret := getEnv("JWT_SECRET", "supersecretkey")

	log.Printf("Starting API Gateway on port %s", port)
	log.Printf("User Service: %s", userServiceURL)
	log.Printf("Board Service: %s", boardServiceURL)
	log.Printf("Web Service:  %s", webServiceURL)
	log.Printf("Notification Service: %s", notificationServiceURL)

	userProxy, err := createReverseProxy(userServiceURL)
	if err != nil {
		log.Fatalf("Failed to create user service proxy: %v", err)
	}

	boardProxy, err := createReverseProxy(boardServiceURL)
	if err != nil {
		log.Fatalf("Failed to create board service proxy: %v", err)
	}

	webProxy, err := createReverseProxy(webServiceURL)
	if err != nil {
		log.Fatalf("Failed to create web service proxy: %v", err)
	}

	notificationProxy, err := createReverseProxy(notificationServiceURL)
	if err != nil {
		log.Fatalf("Failed to create notification service proxy: %v", err)
	}

	r := chi.NewRouter()

	// Global Middlewares
	r.Use(chiMiddleware.Logger)
	r.Use(chiMiddleware.Recoverer)
	r.Use(middleware.RateLimit(10.0, 20.0)) // 10 rps with a burst of 20

	// CSRF Double Submit Validation Middleware (only on POST/PUT/DELETE)
	r.Use(middleware.CSRF())

	// Central JWT Auth Middleware (intercepts and injects X-User-ID)
	r.Use(middleware.Auth(jwtSecret))

	// Routes Definition

	// 1. User Auth API endpoints
	r.Route("/api/v1/users", func(r chi.Router) {
		r.HandleFunc("/*", func(w http.ResponseWriter, req *http.Request) {
			userProxy.ServeHTTP(w, req)
		})
	})

	// 2. Board CRUD API endpoints
	r.Route("/api/v1/boards", func(r chi.Router) {
		r.HandleFunc("/*", func(w http.ResponseWriter, req *http.Request) {
			boardProxy.ServeHTTP(w, req)
		})
	})

	// 2.2. Card CRUD API endpoints
	r.Route("/api/v1/cards", func(r chi.Router) {
		r.HandleFunc("/*", func(w http.ResponseWriter, req *http.Request) {
			boardProxy.ServeHTTP(w, req)
		})
	})

	// 2.5. Notification API endpoints
	r.Route("/api/v1/notifications", func(r chi.Router) {
		r.HandleFunc("/*", func(w http.ResponseWriter, req *http.Request) {
			notificationProxy.ServeHTTP(w, req)
		})
	})

	// 3. Web UI routes and static assets (catch-all forwards to web-service)
	r.HandleFunc("/*", func(w http.ResponseWriter, req *http.Request) {
		// Clean the host headers to match proxy target
		webProxy.ServeHTTP(w, req)
	})

	log.Fatal(http.ListenAndServe(":"+port, r))
}

func createReverseProxy(target string) (*httputil.ReverseProxy, error) {
	url, err := url.Parse(target)
	if err != nil {
		return nil, err
	}

	proxy := httputil.NewSingleHostReverseProxy(url)

	originalDirector := proxy.Director
	proxy.Director = func(req *http.Request) {
		originalDirector(req)
		
		// Set headers to support microservices tracking
		req.Header.Set("X-Forwarded-Host", req.Header.Get("Host"))
		req.Host = url.Host

		// Set scheme and path forwards correctly
		if strings.HasPrefix(target, "https") {
			req.URL.Scheme = "https"
		} else {
			req.URL.Scheme = "http"
		}
	}

	return proxy, nil
}

func getEnv(key, fallback string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return fallback
}
