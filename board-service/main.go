package main

import (
	"log"
	"net/http"
	"os"

	"github.com/user/trello-lite/board-service/event"
	"github.com/user/trello-lite/board-service/handler"
	"github.com/user/trello-lite/board-service/repository"
	"github.com/user/trello-lite/board-service/service"
)

func main() {
	port := getEnv("PORT", "8082")
	dbPath := getEnv("DATABASE_URL", "board.db")
	redisAddr := getEnv("REDIS_ADDR", "localhost:6379")
	streamName := getEnv("REDIS_STREAM_NAME", "due-date-events")

	log.Printf("Connecting to Board Database at %s", dbPath)
	repo, err := repository.NewSQLiteBoardRepository(dbPath)
	if err != nil {
		log.Fatalf("Failed to initialize board repository: %v", err)
	}

	if err := repo.Init(); err != nil {
		log.Fatalf("Failed to create board tables: %v", err)
	}

	log.Printf("Connecting to Redis at %s for event stream %s", redisAddr, streamName)
	publisher := event.NewRedisEventPublisher(redisAddr, streamName)

	svc := service.NewBoardService(repo, publisher)
	h := handler.NewBoardHandler(svc)

	mux := http.NewServeMux()
	
	// Boards CRUD
	mux.HandleFunc("GET /api/v1/boards", h.HandleBoards)
	mux.HandleFunc("POST /api/v1/boards", h.HandleBoards)
	mux.HandleFunc("GET /api/v1/boards/{id}", h.HandleBoardDetail)
	
	// Lists CRUD
	mux.HandleFunc("POST /api/v1/boards/lists", h.CreateList)
	mux.HandleFunc("POST /api/v1/boards/lists/{list_id}/reorder", h.ReorderCards)
	
	// Cards CRUD
	mux.HandleFunc("GET /api/v1/cards/{card_id}", h.GetCard)
	mux.HandleFunc("POST /api/v1/cards", h.CreateCard)
	mux.HandleFunc("PUT /api/v1/cards/{card_id}", h.UpdateCard)
	mux.HandleFunc("DELETE /api/v1/cards/{card_id}", h.DeleteCard)
	
	// Comments CRUD
	mux.HandleFunc("POST /api/v1/boards/{id}/cards/{card_id}/comments", h.CreateComment)
	mux.HandleFunc("GET /api/v1/boards/{id}/cards/{card_id}/comments", h.GetComments)

	// Boards Archive/Restore
	mux.HandleFunc("POST /api/v1/boards/{id}/archive", h.ArchiveBoard)
	mux.HandleFunc("POST /api/v1/boards/{id}/restore", h.RestoreBoard)
	mux.HandleFunc("GET /api/v1/boards/archived", h.GetArchivedBoards)

	// Cards Archive/Restore/Assigned
	mux.HandleFunc("POST /api/v1/cards/{card_id}/archive", h.ArchiveCard)
	mux.HandleFunc("POST /api/v1/cards/{card_id}/restore", h.RestoreCard)
	mux.HandleFunc("GET /api/v1/boards/{id}/cards/archived", h.GetArchivedCards)
	mux.HandleFunc("GET /api/v1/cards/assigned", h.GetAssignedCards)

	// Labels CRUD
	mux.HandleFunc("GET /api/v1/boards/{id}/labels", h.GetLabels)
	mux.HandleFunc("POST /api/v1/boards/{id}/labels", h.CreateLabel)
	mux.HandleFunc("DELETE /api/v1/boards/labels/{label_id}", h.DeleteLabel)
	mux.HandleFunc("POST /api/v1/cards/{card_id}/labels/{label_id}", h.AddLabelToCard)
	mux.HandleFunc("DELETE /api/v1/cards/{card_id}/labels/{label_id}", h.RemoveLabelFromCard)

	// Board Members/RBAC
	mux.HandleFunc("GET /api/v1/boards/{id}/members", h.GetBoardMembers)
	mux.HandleFunc("POST /api/v1/boards/{id}/members", h.AddBoardMember)
	mux.HandleFunc("DELETE /api/v1/boards/{id}/members/{user_id}", h.RemoveBoardMember)

	// Search
	mux.HandleFunc("GET /api/v1/search", h.Search)

	// Analytics / History
	mux.HandleFunc("GET /api/v1/boards/{id}/history", h.GetCardHistory)

	log.Printf("Starting Board Service on port %s", port)
	if err := http.ListenAndServe(":"+port, mux); err != nil {
		log.Fatalf("Board Service crashed: %v", err)
	}
}

func getEnv(key, fallback string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return fallback
}
