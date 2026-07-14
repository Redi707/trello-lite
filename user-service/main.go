package main

import (
	"log"
	"net/http"
	"os"

	"github.com/user/trello-lite/user-service/handler"
	"github.com/user/trello-lite/user-service/repository"
	"github.com/user/trello-lite/user-service/service"
)

func main() {
	port := getEnv("PORT", "8081")
	dbPath := getEnv("DATABASE_URL", "user.db")
	jwtSecret := getEnv("JWT_SECRET", "supersecretkey")

	log.Printf("Initializing User Database at %s", dbPath)
	repo, err := repository.NewSQLiteUserRepository(dbPath)
	if err != nil {
		log.Fatalf("Failed to connect to SQLite: %v", err)
	}

	if err := repo.Init(); err != nil {
		log.Fatalf("Failed to initialize database tables: %v", err)
	}

	svc := service.NewUserService(repo, jwtSecret)
	h := handler.NewUserHandler(svc)

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/users/register", h.Register)
	mux.HandleFunc("POST /api/v1/users/login", h.Login)
	mux.HandleFunc("GET /api/v1/users/{id}", h.GetUser)
	mux.HandleFunc("GET /api/v1/users", h.ListUsers)

	log.Printf("Starting User Service on port %s", port)
	if err := http.ListenAndServe(":"+port, mux); err != nil {
		log.Fatalf("User Service crashed: %v", err)
	}
}

func getEnv(key, fallback string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return fallback
}
