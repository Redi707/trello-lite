package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	_ "github.com/glebarez/go-sqlite"
	"github.com/redis/go-redis/v9"
)

type Notification struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"user_id"`
	Message   string    `json:"message"`
	IsRead    bool      `json:"is_read"`
	CreatedAt time.Time `json:"created_at"`
}

var db *sql.DB

func main() {
	port := getEnv("PORT", "8084")
	dbPath := getEnv("DATABASE_URL", "notification.db")
	redisAddr := getEnv("REDIS_ADDR", "localhost:6379")
	streamName := getEnv("REDIS_STREAM_NAME", "due-date-events")
	groupName := getEnv("REDIS_GROUP_NAME", "notification-group")
	consumerName := getEnv("REDIS_CONSUMER_NAME", "notification-consumer-1")

	log.Printf("Starting Notification Service...")
	log.Printf("Initializing SQLite Database at %s", dbPath)

	var err error
	db, err = sql.Open("sqlite", dbPath)
	if err != nil {
		log.Fatalf("Failed to open SQLite database: %v", err)
	}
	defer db.Close()

	if err := initDatabase(); err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}

	log.Printf("Connecting to Redis at %s", redisAddr)
	rdb := redis.NewClient(&redis.Options{
		Addr: redisAddr,
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Wait for Redis to be available
	for i := 0; i < 15; i++ {
		_, err := rdb.Ping(ctx).Result()
		if err == nil {
			break
		}
		log.Printf("Waiting for Redis to start... (%d/15)", i+1)
		time.Sleep(2 * time.Second)
	}

	// Create stream group if not exists
	err = rdb.XGroupCreateMkStream(ctx, streamName, groupName, "0").Err()
	if err != nil {
		log.Printf("Group creation message (may already exist): %v", err)
	} else {
		log.Printf("Created consumer group '%s' for stream '%s'", groupName, streamName)
	}

	// Start Redis Stream Consumer in a goroutine
	go consumeEvents(ctx, rdb, streamName, groupName, consumerName)

	// Setup HTTP Handlers
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/notifications", handleGetNotifications)
	mux.HandleFunc("POST /api/v1/notifications/{id}/read", handleMarkAsRead)
	mux.HandleFunc("DELETE /api/v1/notifications", handleClearNotifications)

	server := &http.Server{
		Addr:    ":" + port,
		Handler: mux,
	}

	// Graceful shutdown setup
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigChan
		log.Printf("Shutting down Notification Service...")
		cancel()
		server.Shutdown(context.Background())
	}()

	log.Printf("Starting HTTP API Server on port %s", port)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("HTTP server failed: %v", err)
	}
}

func initDatabase() error {
	query := `
	CREATE TABLE IF NOT EXISTS notifications (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id INTEGER NOT NULL,
		message TEXT NOT NULL,
		is_read INTEGER DEFAULT 0 NOT NULL,
		created_at DATETIME NOT NULL
	);`
	_, err := db.Exec(query)
	return err
}

func consumeEvents(ctx context.Context, rdb *redis.Client, streamName, groupName, consumerName string) {
	log.Printf("Listening for events from Redis Stream: %s...", streamName)

	for {
		select {
		case <-ctx.Done():
			log.Printf("Redis Consumer loop exited.")
			return
		default:
			streams, err := rdb.XReadGroup(ctx, &redis.XReadGroupArgs{
				Group:    groupName,
				Consumer: consumerName,
				Streams:  []string{streamName, ">"},
				Count:    1,
				Block:    5 * time.Second,
			}).Result()

			if err != nil {
				if err == redis.Nil {
					continue
				}
				log.Printf("Error reading stream events: %v", err)
				time.Sleep(2 * time.Second)
				continue
			}

			for _, stream := range streams {
				for _, msg := range stream.Messages {
					processEvent(msg.Values)
					rdb.XAck(ctx, streamName, groupName, msg.ID)
				}
			}
		}
	}
}

func processEvent(values map[string]interface{}) {
	notificationType := fmt.Sprintf("%v", values["notification_type"])
	cardID := fmt.Sprintf("%v", values["card_id"])
	title := fmt.Sprintf("%v", values["title"])
	boardID := fmt.Sprintf("%v", values["board_id"])
	
	ownerIDStr := fmt.Sprintf("%v", values["owner_id"])
	ownerID, _ := strconv.ParseInt(ownerIDStr, 10, 64)

	assignedIDStr := fmt.Sprintf("%v", values["assigned_user_id"])
	assignedUserID, _ := strconv.ParseInt(assignedIDStr, 10, 64)

	log.Printf("Processing event %s for Card %s", notificationType, cardID)

	switch notificationType {
	case "due_date":
		dueDateStr := fmt.Sprintf("%v", values["due_date"])
		parsedTime, err := time.Parse(time.RFC3339, dueDateStr)
		if err == nil {
			dueDateStr = parsedTime.Format("2006-01-02")
		}
		msg := fmt.Sprintf("Reminder: Card '%s' is due on %s", title, dueDateStr)
		
		// Notify assignee, or fallback to board owner
		targetUserID := assignedUserID
		if targetUserID == 0 {
			targetUserID = ownerID
		}

		if targetUserID > 0 {
			insertNotification(targetUserID, msg)
		}

	case "card_assigned":
		msg := fmt.Sprintf("You have been assigned to Card '%s' on Board #%s", title, boardID)
		if assignedUserID > 0 {
			insertNotification(assignedUserID, msg)
		}

	case "comment_added":
		commenterEmail := fmt.Sprintf("%v", values["commenter_email"])
		commenterIDStr := fmt.Sprintf("%v", values["commenter_id"])
		commenterID, _ := strconv.ParseInt(commenterIDStr, 10, 64)
		commentText := fmt.Sprintf("%v", values["comment_text"])

		msg := fmt.Sprintf("%s commented on Card '%s': %q", commenterEmail, title, commentText)

		// Notify owner (if not the commenter)
		if ownerID > 0 && ownerID != commenterID {
			insertNotification(ownerID, msg)
		}

		// Notify assignee (if not the commenter)
		if assignedUserID > 0 && assignedUserID != commenterID && assignedUserID != ownerID {
			insertNotification(assignedUserID, msg)
		}
	}
}

func insertNotification(userID int64, message string) {
	query := `INSERT INTO notifications (user_id, message, is_read, created_at) VALUES (?, ?, 0, ?)`
	_, err := db.Exec(query, userID, message, time.Now())
	if err != nil {
		log.Printf("Failed to insert notification for User %d: %v", userID, err)
	} else {
		log.Printf("Notification created for User %d: %s", userID, message)
	}
}

func handleGetNotifications(w http.ResponseWriter, r *http.Request) {
	uidStr := r.URL.Query().Get("user_id")
	uid, err := strconv.ParseInt(uidStr, 10, 64)
	if err != nil || uid == 0 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error": "user_id is required"}`))
		return
	}

	query := `SELECT id, user_id, message, is_read, created_at FROM notifications WHERE user_id = ? ORDER BY created_at DESC LIMIT 50`
	rows, err := db.Query(query, uid)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error": "Failed to fetch notifications"}`))
		return
	}
	defer rows.Close()

	notifications := []Notification{}
	for rows.Next() {
		var n Notification
		var isReadInt int
		var createdStr string
		if err := rows.Scan(&n.ID, &n.UserID, &n.Message, &isReadInt, &createdStr); err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusInternalServerError)
			w.Write([]byte(`{"error": "Failed to scan notifications"}`))
			return
		}
		n.IsRead = isReadInt == 1
		
		t, err := time.Parse(time.RFC3339, createdStr)
		if err == nil {
			n.CreatedAt = t
		} else {
			t, err = time.Parse("2006-01-02 15:04:05.999999999-07:00", createdStr)
			if err == nil {
				n.CreatedAt = t
			} else {
				n.CreatedAt = time.Now()
			}
		}

		notifications = append(notifications, n)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(notifications)
}

func handleMarkAsRead(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || id == 0 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error": "Invalid notification ID"}`))
		return
	}

	query := `UPDATE notifications SET is_read = 1 WHERE id = ?`
	_, err = db.Exec(query, id)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error": "Failed to update notification"}`))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"message": "Notification marked as read"}`))
}

func handleClearNotifications(w http.ResponseWriter, r *http.Request) {
	uidStr := r.URL.Query().Get("user_id")
	uid, err := strconv.ParseInt(uidStr, 10, 64)
	if err != nil || uid == 0 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error": "user_id is required"}`))
		return
	}

	query := `DELETE FROM notifications WHERE user_id = ?`
	_, err = db.Exec(query, uid)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error": "Failed to clear notifications"}`))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"message": "Notifications cleared"}`))
}

func getEnv(key, fallback string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return fallback
}
