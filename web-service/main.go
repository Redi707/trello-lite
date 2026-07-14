package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/redis/go-redis/v9"
)

type User struct {
	ID        int64     `json:"id"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"created_at"`
}

type Board struct {
	ID         int64         `json:"id"`
	OwnerID    int64         `json:"owner_id"`
	Title      string        `json:"title"`
	IsArchived bool          `json:"is_archived"`
	CreatedAt  time.Time     `json:"created_at"`
	Lists      []List        `json:"lists,omitempty"`
	Members    []BoardMember `json:"members,omitempty"`
}

type BoardMember struct {
	BoardID int64  `json:"board_id"`
	UserID  int64  `json:"user_id"`
	Role    string `json:"role"`
}

type Label struct {
	ID      int64  `json:"id"`
	BoardID int64  `json:"board_id"`
	Name    string `json:"name"`
	Color   string `json:"color"`
}

type List struct {
	ID        int64     `json:"id"`
	BoardID   int64     `json:"board_id"`
	Title     string    `json:"title"`
	Position  int       `json:"position"`
	CreatedAt time.Time `json:"created_at"`
	Cards     []Card    `json:"cards,omitempty"`
}

type Card struct {
	ID             int64      `json:"id"`
	ListID         int64      `json:"list_id"`
	BoardID        int64      `json:"board_id,omitempty"`
	Title          string     `json:"title"`
	Description    string     `json:"description"`
	Position       int        `json:"position"`
	DueDate        *time.Time `json:"due_date,omitempty"`
	AssignedUserID *int64     `json:"assigned_user_id,omitempty"`
	Priority       string     `json:"priority"`
	IsArchived     bool       `json:"is_archived"`
	Labels         []Label    `json:"labels,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
}

type CardHistory struct {
	ID        int64      `json:"id"`
	CardID    int64      `json:"card_id"`
	ListID    int64      `json:"list_id"`
	ListTitle string     `json:"list_title,omitempty"`
	EnteredAt time.Time  `json:"entered_at"`
	LeftAt    *time.Time `json:"left_at,omitempty"`
}

type Comment struct {
	ID        int64     `json:"id"`
	CardID    int64     `json:"card_id"`
	BoardID   int64     `json:"board_id,omitempty"`
	UserID    int64     `json:"user_id"`
	UserEmail string    `json:"user_email"`
	Text      string    `json:"text"`
	CreatedAt time.Time `json:"created_at"`
}

type Notification struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"user_id"`
	Message   string    `json:"message"`
	IsRead    bool      `json:"is_read"`
	CreatedAt time.Time `json:"created_at"`
}

type webServer struct {
	userServiceURL         string
	boardServiceURL        string
	notificationServiceURL string
	templates              map[string]*template.Template
	rdb                    *redis.Client
}

func main() {
	port := getEnv("PORT", "8083")
	userSvcURL := getEnv("USER_SERVICE_URL", "http://localhost:8081")
	boardSvcURL := getEnv("BOARD_SERVICE_URL", "http://localhost:8082")
	notificationSvcURL := getEnv("NOTIFICATION_SERVICE_URL", "http://localhost:8084")

	log.Printf("Initializing Web Frontend Service...")
	log.Printf("User Service Target: %s", userSvcURL)
	log.Printf("Board Service Target: %s", boardSvcURL)
	log.Printf("Notification Service Target: %s", notificationSvcURL)

	// Parse templates with custom helper functions
	funcs := template.FuncMap{
		"isOverdue": func(t *time.Time) bool {
			if t == nil {
				return false
			}
			return t.Before(time.Now())
		},
		"todayDate": func() string {
			return time.Now().Format("2006-01-02")
		},
		"getUserEmail": func(userID *int64, userMap map[int64]string) string {
			if userID == nil {
				return "Unassigned"
			}
			if email, ok := userMap[*userID]; ok {
				return email
			}
			return fmt.Sprintf("User #%d", *userID)
		},
		"getUserEmailFromID": func(userID int64, userMap map[int64]string) string {
			if email, ok := userMap[userID]; ok {
				return email
			}
			return fmt.Sprintf("User #%d", userID)
		},
		"formatDate": func(t *time.Time) string {
			if t == nil {
				return ""
			}
			return t.Format("Jan 02, 2006")
		},
		"formatInputDate": func(t *time.Time) string {
			if t == nil {
				return ""
			}
			return t.Format("2006-01-02")
		},
		"map": func(pairs ...interface{}) (map[string]interface{}, error) {
			if len(pairs)%2 != 0 {
				return nil, errors.New("invalid map call")
			}
			m := make(map[string]interface{})
			for i := 0; i < len(pairs); i += 2 {
				key, ok := pairs[i].(string)
				if !ok {
					return nil, errors.New("map keys must be strings")
				}
				m[key] = pairs[i+1]
			}
			return m, nil
		},
		"isSelectedUser": func(userID int64, card interface{}) bool {
			if card == nil {
				return false
			}
			switch c := card.(type) {
			case Card:
				return c.AssignedUserID != nil && userID == *c.AssignedUserID
			case *Card:
				return c != nil && c.AssignedUserID != nil && userID == *c.AssignedUserID
			}
			return false
		},
	}

	templates := make(map[string]*template.Template)
	templates["login"] = template.Must(template.New("").Funcs(funcs).ParseFiles("templates/layout.html", "templates/login.html"))
	templates["dashboard"] = template.Must(template.New("").Funcs(funcs).ParseFiles("templates/layout.html", "templates/dashboard.html"))
	templates["board"] = template.Must(template.New("").Funcs(funcs).ParseFiles("templates/layout.html", "templates/board.html"))
	templates["calendar"] = template.Must(template.New("").Funcs(funcs).ParseFiles("templates/layout.html", "templates/calendar.html"))
	templates["analytics"] = template.Must(template.New("").Funcs(funcs).ParseFiles("templates/layout.html", "templates/analytics.html"))
	templates["my-tasks"] = template.Must(template.New("").Funcs(funcs).ParseFiles("templates/layout.html", "templates/my_tasks.html"))
	templates["notifications"] = template.Must(template.New("").Funcs(funcs).ParseFiles("templates/notifications.html"))
	templates["search-results"] = template.Must(template.New("").Funcs(funcs).ParseFiles("templates/search_results.html"))

	redisAddr := getEnv("REDIS_ADDR", "localhost:6379")
	log.Printf("Connecting to Redis at %s for SSE updates...", redisAddr)
	rdb := redis.NewClient(&redis.Options{
		Addr: redisAddr,
	})

	ws := &webServer{
		userServiceURL:         userSvcURL,
		boardServiceURL:        boardSvcURL,
		notificationServiceURL: notificationSvcURL,
		templates:              templates,
		rdb:                    rdb,
	}

	r := chi.NewRouter()

	// Serve CSS/JS Static assets
	fileServer := http.FileServer(http.Dir("./static"))
	r.Handle("/static/*", http.StripPrefix("/static/", fileServer))

	// Public Auth Pages
	r.Get("/login", ws.handleLoginGet)
	r.Post("/login", ws.handleLoginPost)
	r.Get("/register", ws.handleRegisterGet)
	r.Post("/register", ws.handleRegisterPost)
	r.Post("/logout", ws.handleLogoutPost)

	// Protected Workspace Pages
	r.Group(func(r chi.Router) {
		r.Use(ws.requireAuth)
		
		r.Get("/", ws.handleDashboardGet)
		r.Get("/dashboard", ws.handleDashboardGet)
		r.Get("/search", ws.handleSearchGet)
		r.Get("/my-tasks", ws.handleMyTasksGet)
		
		// Board CRUD
		r.Get("/boards/new", ws.handleNewBoardGet)
		r.Post("/boards", ws.handleNewBoardPost)
		r.Get("/boards/{id}", ws.handleBoardGet)
		r.Get("/boards/{id}/live", ws.handleBoardLiveSSE)
		r.Get("/boards/{id}/calendar", ws.handleBoardCalendarGet)
		r.Get("/boards/{id}/analytics", ws.handleBoardAnalyticsGet)
		r.Post("/boards/{id}/archive", ws.handleBoardArchive)
		r.Post("/boards/{id}/restore", ws.handleBoardRestore)
		
		// Lists
		r.Get("/boards/{id}/lists/new", ws.handleNewListGet)
		r.Get("/boards/{id}/lists/cancel-add", ws.handleCancelListAdd)
		r.Post("/boards/{id}/lists", ws.handleNewListPost)
		
		// Cards
		r.Get("/boards/{id}/lists/{list_id}/cards/new", ws.handleNewCardGet)
		r.Post("/boards/{id}/cards", ws.handleNewCardPost)
		r.Get("/boards/{id}/cards/{card_id}/edit", ws.handleEditCardGet)
		r.Post("/boards/{id}/cards/{card_id}", ws.handleEditCardPost)
		r.Delete("/boards/{id}/cards/{card_id}", ws.handleDeleteCard)
		r.Post("/boards/{id}/cards/{card_id}/archive", ws.handleCardArchive)
		r.Post("/boards/{id}/cards/{card_id}/restore", ws.handleCardRestore)
		r.Get("/boards/{id}/archived-cards", ws.handleArchivedCardsGet)
		
		// Comments
		r.Post("/boards/{id}/cards/{card_id}/comments", ws.handleNewCommentPost)

		// Labels in Modal
		r.Delete("/boards/{id}/cards/{card_id}/labels/{label_id}", ws.handleDeleteLabelInModal)
		r.Post("/boards/{id}/cards/{card_id}/labels/new", ws.handleCreateLabelInModal)

		// Board Members/RBAC
		r.Get("/boards/{id}/members", ws.handleBoardMembersGet)
		r.Post("/boards/{id}/members", ws.handleBoardMemberAdd)
		r.Delete("/boards/{id}/members/{user_id}", ws.handleBoardMemberRemove)

		// Notifications
		r.Get("/notifications", ws.handleNotificationsGet)
		r.Post("/notifications/{id}/read", ws.handleNotificationReadPost)
		r.Delete("/notifications", ws.handleNotificationsClear)

		// Lists Reordering
		r.Post("/boards/{id}/lists/{list_id}/reorder", ws.handleCardsReorder)
	})

	log.Printf("Starting Web Service on port %s", port)
	if err := http.ListenAndServe(":"+port, r); err != nil {
		log.Fatalf("Web Service crashed: %v", err)
	}
}

// Auth Middleware (trusting Gateway's verification, redirecting if X-User-ID is missing)
func (s *webServer) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		uidStr := r.Header.Get("X-User-ID")
		if uidStr == "" {
			// Fallback: If not authenticated, redirect to /login
			if isHTMXRequest(r) {
				w.Header().Set("HX-Redirect", "/login")
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Helper methods to communicate with Go Backend microservices
func (s *webServer) callBackend(method, url string, userID int64, body interface{}, responseTarget interface{}) (int, error) {
	var bodyReader io.Reader
	if body != nil {
		bData, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		bodyReader = bytes.NewBuffer(bData)
	}

	req, err := http.NewRequest(method, url, bodyReader)
	if err != nil {
		return 0, err
	}

	req.Header.Set("Content-Type", "application/json")
	if userID > 0 {
		req.Header.Set("X-User-ID", strconv.FormatInt(userID, 10))
	}

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	if responseTarget != nil && resp.StatusCode >= 200 && resp.StatusCode < 300 {
		if err := json.NewDecoder(resp.Body).Decode(responseTarget); err != nil {
			return resp.StatusCode, err
		}
	}

	return resp.StatusCode, nil
}

func (s *webServer) getLoggedUser(r *http.Request) (*User, int64) {
	uidStr := r.Header.Get("X-User-ID")
	if uidStr == "" {
		return nil, 0
	}
	uid, err := strconv.ParseInt(uidStr, 10, 64)
	if err != nil {
		return nil, 0
	}

	var user User
	url := fmt.Sprintf("%s/api/v1/users/%d", s.userServiceURL, uid)
	code, err := s.callBackend("GET", url, 0, nil, &user)
	if err != nil || code != http.StatusOK {
		return nil, uid
	}
	return &user, uid
}

// CSRF Handling
func (s *webServer) getCSRFToken(w http.ResponseWriter, r *http.Request) string {
	cookie, err := r.Cookie("trello_csrf")
	if err == nil && cookie.Value != "" {
		return cookie.Value
	}

	// Generate 32 bytes token
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return ""
	}
	token := hex.EncodeToString(b)

	http.SetCookie(w, &http.Cookie{
		Name:     "trello_csrf",
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   false,
		SameSite: http.SameSiteLaxMode,
	})
	return token
}

func isHTMXRequest(r *http.Request) bool {
	return r.Header.Get("HX-Request") == "true"
}

// Handlers implementation
func (s *webServer) handleLoginGet(w http.ResponseWriter, r *http.Request) {
	csrf := s.getCSRFToken(w, r)
	data := map[string]interface{}{
		"CSRFToken": csrf,
	}
	
	if isHTMXRequest(r) {
		s.render(w, "login", "login-form", data)
		return
	}
	
	s.render(w, "login", "layout", data)
}

func (s *webServer) handleLoginPost(w http.ResponseWriter, r *http.Request) {
	email := r.FormValue("email")
	password := r.FormValue("password")

	payload := map[string]string{
		"email":    email,
		"password": password,
	}

	var loginResp struct {
		Token string `json:"token"`
		User  User   `json:"user"`
	}

	url := fmt.Sprintf("%s/api/v1/users/login", s.userServiceURL)
	code, err := s.callBackend("POST", url, 0, payload, &loginResp)
	
	if err != nil || code != http.StatusOK {
		csrf := s.getCSRFToken(w, r)
		data := map[string]interface{}{
			"CSRFToken": csrf,
			"Email":     email,
			"Error":     "Invalid email or password",
		}
		s.render(w, "login", "login-form", data)
		return
	}

	// Set session cookie
	http.SetCookie(w, &http.Cookie{
		Name:     "trello_session",
		Value:    loginResp.Token,
		Path:     "/",
		Expires:  time.Now().Add(24 * time.Hour),
		HttpOnly: true,
		Secure:   false, // set to false for local dev simplicity
		SameSite: http.SameSiteLaxMode,
	})

	// Redirect using HTMX Header
	w.Header().Set("HX-Redirect", "/dashboard")
	w.WriteHeader(http.StatusOK)
}

func (s *webServer) handleRegisterGet(w http.ResponseWriter, r *http.Request) {
	csrf := s.getCSRFToken(w, r)
	data := map[string]interface{}{
		"CSRFToken":    csrf,
		"RegisterMode": true,
	}
	
	if isHTMXRequest(r) {
		s.render(w, "login", "register-form", data)
		return
	}
	
	s.render(w, "login", "layout", data)
}

func (s *webServer) handleRegisterPost(w http.ResponseWriter, r *http.Request) {
	email := r.FormValue("email")
	password := r.FormValue("password")

	if len(password) < 6 {
		csrf := s.getCSRFToken(w, r)
		data := map[string]interface{}{
			"CSRFToken":    csrf,
			"Email":        email,
			"RegisterMode": true,
			"Error":        "Password must be at least 6 characters long",
		}
		s.render(w, "login", "register-form", data)
		return
	}

	payload := map[string]string{
		"email":    email,
		"password": password,
	}

	url := fmt.Sprintf("%s/api/v1/users/register", s.userServiceURL)
	code, err := s.callBackend("POST", url, 0, payload, nil)

		csrf := s.getCSRFToken(w, r)
		if err != nil || code != http.StatusCreated {
			errMsg := "Registration failed. Try a different email."
			if code == http.StatusConflict {
				errMsg = "An account with this email already exists."
			}
			data := map[string]interface{}{
				"CSRFToken":    csrf,
				"Email":        email,
				"RegisterMode": true,
				"Error":        errMsg,
			}
			s.render(w, "login", "register-form", data)
			return
		}

	// Success, render the login form with Success message
	data := map[string]interface{}{
		"CSRFToken": csrf,
		"Success":   true,
		"Email":     email,
	}
	s.render(w, "login", "login-form", data)
}

func (s *webServer) handleLogoutPost(w http.ResponseWriter, r *http.Request) {
	// Clear cookie
	http.SetCookie(w, &http.Cookie{
		Name:     "trello_session",
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		HttpOnly: true,
		Secure:   false,
		SameSite: http.SameSiteLaxMode,
	})

	w.Header().Set("HX-Redirect", "/login")
	w.WriteHeader(http.StatusOK)
}

func (s *webServer) handleDashboardGet(w http.ResponseWriter, r *http.Request) {
	user, uid := s.getLoggedUser(r)
	if user == nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	var boards []Board
	url := fmt.Sprintf("%s/api/v1/boards", s.boardServiceURL)
	code, err := s.callBackend("GET", url, uid, nil, &boards)
	if err != nil || code != http.StatusOK {
		boards = []Board{}
	}

	var archivedBoards []Board
	archivedURL := fmt.Sprintf("%s/api/v1/boards/archived", s.boardServiceURL)
	code, err = s.callBackend("GET", archivedURL, uid, nil, &archivedBoards)
	if err != nil || code != http.StatusOK {
		archivedBoards = []Board{}
	}

	csrf := s.getCSRFToken(w, r)
	data := map[string]interface{}{
		"CSRFToken":      csrf,
		"User":           user,
		"Boards":         boards,
		"ArchivedBoards": archivedBoards,
	}

	s.render(w, "dashboard", "layout", data)
}

func (s *webServer) handleNewBoardGet(w http.ResponseWriter, r *http.Request) {
	s.render(w, "dashboard", "new-board-modal", nil)
}

func (s *webServer) handleNewBoardPost(w http.ResponseWriter, r *http.Request) {
	_, uid := s.getLoggedUser(r)
	title := r.FormValue("title")

	payload := map[string]string{
		"title": title,
	}

	url := fmt.Sprintf("%s/api/v1/boards", s.boardServiceURL)
	s.callBackend("POST", url, uid, payload, nil)

	// Fetch updated boards list
	var boards []Board
	fetchURL := fmt.Sprintf("%s/api/v1/boards", s.boardServiceURL)
	s.callBackend("GET", fetchURL, uid, nil, &boards)

	data := map[string]interface{}{
		"Boards": boards,
	}
	s.render(w, "dashboard", "boards-list-fragment", data)
}

func (s *webServer) handleBoardGet(w http.ResponseWriter, r *http.Request) {
	user, uid := s.getLoggedUser(r)
	if user == nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	idStr := chi.URLParam(r, "id")
	boardID, _ := strconv.ParseInt(idStr, 10, 64)

	var board Board
	url := fmt.Sprintf("%s/api/v1/boards/%d", s.boardServiceURL, boardID)
	code, err := s.callBackend("GET", url, uid, nil, &board)

	if err != nil || code != http.StatusOK {
		http.Redirect(w, r, "/dashboard", http.StatusSeeOther)
		return
	}

	var labels []Label
	labelsURL := fmt.Sprintf("%s/api/v1/boards/%d/labels", s.boardServiceURL, boardID)
	s.callBackend("GET", labelsURL, uid, nil, &labels)

	userMap := s.getUserMap(uid)
	csrf := s.getCSRFToken(w, r)
	data := map[string]interface{}{
		"CSRFToken": csrf,
		"User":      user,
		"Board":     board,
		"Labels":    labels,
		"UserMap":   userMap,
	}

	if r.Header.Get("HX-Request") == "true" {
		s.render(w, "board", "board-workspace-fragment", data)
	} else {
		s.render(w, "board", "layout", data)
	}
}

func (s *webServer) handleNewListGet(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	boardID, _ := strconv.ParseInt(idStr, 10, 64)

	data := map[string]interface{}{
		"ID": boardID,
	}
	s.render(w, "board", "add-list-form", data)
}

func (s *webServer) handleCancelListAdd(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	boardID, _ := strconv.ParseInt(idStr, 10, 64)

	data := map[string]interface{}{
		"ID": boardID,
	}
	s.render(w, "board", "add-list-trigger", data)
}

func (s *webServer) handleNewListPost(w http.ResponseWriter, r *http.Request) {
	user, uid := s.getLoggedUser(r)
	boardIDStr := chi.URLParam(r, "id")
	boardID, _ := strconv.ParseInt(boardIDStr, 10, 64)
	title := r.FormValue("title")

	// Get existing lists to calculate position
	var existingBoard Board
	boardURL := fmt.Sprintf("%s/api/v1/boards/%d", s.boardServiceURL, boardID)
	s.callBackend("GET", boardURL, uid, nil, &existingBoard)
	pos := len(existingBoard.Lists) + 1

	payload := map[string]interface{}{
		"board_id": boardID,
		"title":    title,
		"position": pos,
	}

	url := fmt.Sprintf("%s/api/v1/boards/lists", s.boardServiceURL)
	s.callBackend("POST", url, uid, payload, nil)

	// Fetch updated full board details and re-render workspace
	var board Board
	s.callBackend("GET", boardURL, uid, nil, &board)

	data := map[string]interface{}{
		"User":  user,
		"Board": board,
	}
	s.render(w, "board", "board-workspace-fragment", data)
}

func (s *webServer) handleNewCardGet(w http.ResponseWriter, r *http.Request) {
	_, uid := s.getLoggedUser(r)
	boardIDStr := chi.URLParam(r, "id")
	boardID, _ := strconv.ParseInt(boardIDStr, 10, 64)
	listIDStr := chi.URLParam(r, "list_id")
	listID, _ := strconv.ParseInt(listIDStr, 10, 64)

	var users []User
	usersURL := fmt.Sprintf("%s/api/v1/users", s.userServiceURL)
	s.callBackend("GET", usersURL, uid, nil, &users)

	var labels []Label
	labelsURL := fmt.Sprintf("%s/api/v1/boards/%d/labels", s.boardServiceURL, boardID)
	s.callBackend("GET", labelsURL, uid, nil, &labels)

	data := map[string]interface{}{
		"BoardID": boardID,
		"ListID":  listID,
		"Users":   users,
		"Labels":  labels,
		"IsEdit":  false,
	}
	s.render(w, "board", "card-modal", data)
}

func (s *webServer) handleNewCardPost(w http.ResponseWriter, r *http.Request) {
	user, uid := s.getLoggedUser(r)
	boardIDStr := chi.URLParam(r, "id")
	boardID, _ := strconv.ParseInt(boardIDStr, 10, 64)
	listIDStr := r.FormValue("list_id")
	listID, _ := strconv.ParseInt(listIDStr, 10, 64)
	title := r.FormValue("title")
	description := r.FormValue("description")
	dueDateStr := r.FormValue("due_date")
	assignedUserIDStr := r.FormValue("assigned_user_id")

	var dueDate *time.Time
	if dueDateStr != "" {
		parsed, err := time.Parse("2006-01-02", dueDateStr)
		if err == nil {
			dueDate = &parsed
		}
	}

	var assignedUserID *int64
	if assignedUserIDStr != "" && assignedUserIDStr != "0" {
		id, err := strconv.ParseInt(assignedUserIDStr, 10, 64)
		if err == nil {
			assignedUserID = &id
		}
	}

	priority := r.FormValue("priority")

	payload := map[string]interface{}{
		"board_id":         boardID,
		"list_id":          listID,
		"title":            title,
		"description":      description,
		"position":         1000, // default placeholder position
		"due_date":         dueDate,
		"assigned_user_id": assignedUserID,
		"priority":         priority,
	}

	var createdCard Card
	url := fmt.Sprintf("%s/api/v1/cards", s.boardServiceURL)
	s.callBackend("POST", url, uid, payload, &createdCard)

	// Process checked labels
	labelIDs := r.Form["label_ids"]
	for _, lidStr := range labelIDs {
		lid, _ := strconv.ParseInt(lidStr, 10, 64)
		if lid > 0 {
			attachURL := fmt.Sprintf("%s/api/v1/cards/%d/labels/%d", s.boardServiceURL, createdCard.ID, lid)
			s.callBackend("POST", attachURL, uid, nil, nil)
		}
	}

	// Fetch updated full board details and re-render workspace
	var board Board
	boardURL := fmt.Sprintf("%s/api/v1/boards/%d", s.boardServiceURL, boardID)
	s.callBackend("GET", boardURL, uid, nil, &board)

	data := map[string]interface{}{
		"User":  user,
		"Board": board,
	}
	s.render(w, "board", "board-workspace-fragment", data)
}

func (s *webServer) handleEditCardGet(w http.ResponseWriter, r *http.Request) {
	user, uid := s.getLoggedUser(r)
	if user == nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	boardIDStr := chi.URLParam(r, "id")
	boardID, _ := strconv.ParseInt(boardIDStr, 10, 64)
	cardIDStr := chi.URLParam(r, "card_id")
	cardID, _ := strconv.ParseInt(cardIDStr, 10, 64)

	var card Card
	url := fmt.Sprintf("%s/api/v1/cards/%d?board_id=%d", s.boardServiceURL, cardID, boardID)
	code, err := s.callBackend("GET", url, uid, nil, &card)

	if err != nil || code != http.StatusOK {
		w.Write([]byte("Error loading card"))
		return
	}

	var board Board
	boardURL := fmt.Sprintf("%s/api/v1/boards/%d", s.boardServiceURL, boardID)
	s.callBackend("GET", boardURL, uid, nil, &board)

	role := s.getUserRole(user.ID, board)
	hasAuth := s.hasCardAuthority(user.ID, role, card)

	var users []User
	usersURL := fmt.Sprintf("%s/api/v1/users", s.userServiceURL)
	s.callBackend("GET", usersURL, uid, nil, &users)

	var comments []Comment
	commentsURL := fmt.Sprintf("%s/api/v1/boards/%d/cards/%d/comments", s.boardServiceURL, boardID, cardID)
	s.callBackend("GET", commentsURL, uid, nil, &comments)

	var labels []Label
	labelsURL := fmt.Sprintf("%s/api/v1/boards/%d/labels", s.boardServiceURL, boardID)
	s.callBackend("GET", labelsURL, uid, nil, &labels)

	data := map[string]interface{}{
		"BoardID":  boardID,
		"Card":     card,
		"Users":    users,
		"Comments": comments,
		"Labels":   labels,
		"IsEdit":   true,
		"ReadOnly": !hasAuth,
	}
	s.render(w, "board", "card-modal", data)
}

func (s *webServer) handleEditCardPost(w http.ResponseWriter, r *http.Request) {
	user, uid := s.getLoggedUser(r)
	if user == nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	boardIDStr := chi.URLParam(r, "id")
	boardID, _ := strconv.ParseInt(boardIDStr, 10, 64)
	cardIDStr := chi.URLParam(r, "card_id")
	cardID, _ := strconv.ParseInt(cardIDStr, 10, 64)

	var card Card
	url := fmt.Sprintf("%s/api/v1/cards/%d?board_id=%d", s.boardServiceURL, cardID, boardID)
	code, err := s.callBackend("GET", url, uid, nil, &card)
	if err != nil || code != http.StatusOK {
		http.Error(w, "Card not found", http.StatusNotFound)
		return
	}

	var board Board
	boardURL := fmt.Sprintf("%s/api/v1/boards/%d", s.boardServiceURL, boardID)
	s.callBackend("GET", boardURL, uid, nil, &board)

	role := s.getUserRole(user.ID, board)
	if !s.hasCardAuthority(user.ID, role, card) {
		http.Error(w, "Unauthorized changes to tasks assigned to others", http.StatusForbidden)
		return
	}

	listIDStr := r.FormValue("list_id")
	listID, _ := strconv.ParseInt(listIDStr, 10, 64)
	title := r.FormValue("title")
	description := r.FormValue("description")
	dueDateStr := r.FormValue("due_date")
	assignedUserIDStr := r.FormValue("assigned_user_id")

	var dueDate *time.Time
	if dueDateStr != "" {
		parsed, err := time.Parse("2006-01-02", dueDateStr)
		if err == nil {
			dueDate = &parsed
		}
	}

	var assignedUserID *int64
	if assignedUserIDStr != "" && assignedUserIDStr != "0" {
		id, err := strconv.ParseInt(assignedUserIDStr, 10, 64)
		if err == nil {
			assignedUserID = &id
		}
	}

	priority := r.FormValue("priority")

	payload := map[string]interface{}{
		"board_id":         boardID,
		"list_id":          listID,
		"title":            title,
		"description":      description,
		"position":         1000,
		"due_date":         dueDate,
		"assigned_user_id": assignedUserID,
		"priority":         priority,
	}

	// Process label diffs
	var origCard Card
	origURL := fmt.Sprintf("%s/api/v1/cards/%d?board_id=%d", s.boardServiceURL, cardID, boardID)
	s.callBackend("GET", origURL, uid, nil, &origCard)

	labelIDs := r.Form["label_ids"]
	newLabelsMap := make(map[int64]bool)
	for _, lidStr := range labelIDs {
		lid, _ := strconv.ParseInt(lidStr, 10, 64)
		if lid > 0 {
			newLabelsMap[lid] = true
		}
	}

	for _, label := range origCard.Labels {
		if !newLabelsMap[label.ID] {
			detachURL := fmt.Sprintf("%s/api/v1/cards/%d/labels/%d", s.boardServiceURL, cardID, label.ID)
			s.callBackend("DELETE", detachURL, uid, nil, nil)
		}
	}

	origLabelsMap := make(map[int64]bool)
	for _, label := range origCard.Labels {
		origLabelsMap[label.ID] = true
	}

	for lid := range newLabelsMap {
		if !origLabelsMap[lid] {
			attachURL := fmt.Sprintf("%s/api/v1/cards/%d/labels/%d", s.boardServiceURL, cardID, lid)
			s.callBackend("POST", attachURL, uid, nil, nil)
		}
	}

	url = fmt.Sprintf("%s/api/v1/cards/%d", s.boardServiceURL, cardID)
	s.callBackend("PUT", url, uid, payload, nil)

	// Fetch updated full board details and re-render workspace
	boardURL = fmt.Sprintf("%s/api/v1/boards/%d", s.boardServiceURL, boardID)
	s.callBackend("GET", boardURL, uid, nil, &board)

	data := map[string]interface{}{
		"User":  user,
		"Board": board,
	}
	s.render(w, "board", "board-workspace-fragment", data)
}

func (s *webServer) handleDeleteCard(w http.ResponseWriter, r *http.Request) {
	user, uid := s.getLoggedUser(r)
	if user == nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	boardIDStr := chi.URLParam(r, "id")
	boardID, _ := strconv.ParseInt(boardIDStr, 10, 64)
	cardIDStr := chi.URLParam(r, "card_id")
	cardID, _ := strconv.ParseInt(cardIDStr, 10, 64)

	var card Card
	cardURL := fmt.Sprintf("%s/api/v1/cards/%d?board_id=%d", s.boardServiceURL, cardID, boardID)
	code, err := s.callBackend("GET", cardURL, uid, nil, &card)
	if err != nil || code != http.StatusOK {
		http.Error(w, "Card not found", http.StatusNotFound)
		return
	}

	var board Board
	boardURL := fmt.Sprintf("%s/api/v1/boards/%d", s.boardServiceURL, boardID)
	s.callBackend("GET", boardURL, uid, nil, &board)

	role := s.getUserRole(user.ID, board)
	if !s.hasCardAuthority(user.ID, role, card) {
		http.Error(w, "Unauthorized changes to tasks assigned to others", http.StatusForbidden)
		return
	}

	url := fmt.Sprintf("%s/api/v1/cards/%d?board_id=%d", s.boardServiceURL, cardID, boardID)
	s.callBackend("DELETE", url, uid, nil, nil)

	// Fetch updated full board details and re-render workspace
	boardURL = fmt.Sprintf("%s/api/v1/boards/%d", s.boardServiceURL, boardID)
	s.callBackend("GET", boardURL, uid, nil, &board)

	data := map[string]interface{}{
		"User":  user,
		"Board": board,
	}
	s.render(w, "board", "board-workspace-fragment", data)
}

func (s *webServer) handleCardsReorder(w http.ResponseWriter, r *http.Request) {
	user, uid := s.getLoggedUser(r)
	if user == nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	boardIDStr := chi.URLParam(r, "id")
	boardID, _ := strconv.ParseInt(boardIDStr, 10, 64)
	
	listIDStr := chi.URLParam(r, "list_id")
	listID, _ := strconv.ParseInt(listIDStr, 10, 64)

	cardIdsParam := r.FormValue("card_ids")
	var cardIDs []int64
	if cardIdsParam != "" {
		parts := strings.Split(cardIdsParam, ",")
		for _, p := range parts {
			id, err := strconv.ParseInt(strings.TrimSpace(p), 10, 64)
			if err == nil {
				cardIDs = append(cardIDs, id)
			}
		}
	}

	payload := map[string]interface{}{
		"board_id": boardID,
		"card_ids": cardIDs,
	}

	url := fmt.Sprintf("%s/api/v1/boards/lists/%d/reorder", s.boardServiceURL, listID)
	code, err := s.callBackend("POST", url, uid, payload, nil)
	if err != nil || code != http.StatusOK {
		log.Printf("Failed to reorder cards in board-service: %v, code: %d", err, code)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	// Fetch updated full board details and re-render workspace
	var board Board
	boardURL := fmt.Sprintf("%s/api/v1/boards/%d", s.boardServiceURL, boardID)
	s.callBackend("GET", boardURL, uid, nil, &board)

	data := map[string]interface{}{
		"User":  user,
		"Board": board,
	}
	s.render(w, "board", "board-workspace-fragment", data)
}


func (s *webServer) render(w http.ResponseWriter, pageName, templateName string, data interface{}) {
	tmpl, exists := s.templates[pageName]
	if !exists {
		log.Printf("Template for page %s not found", pageName)
		http.Error(w, "Template error", http.StatusInternalServerError)
		return
	}
	err := tmpl.ExecuteTemplate(w, templateName, data)
	if err != nil {
		log.Printf("Failed to execute template %s on page %s: %v", templateName, pageName, err)
		http.Error(w, "Template render error", http.StatusInternalServerError)
	}
}

func getEnv(key, fallback string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return fallback
}

func (s *webServer) handleNewCommentPost(w http.ResponseWriter, r *http.Request) {
	user, uid := s.getLoggedUser(r)
	if user == nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	boardIDStr := chi.URLParam(r, "id")
	boardID, _ := strconv.ParseInt(boardIDStr, 10, 64)
	cardIDStr := chi.URLParam(r, "card_id")
	cardID, _ := strconv.ParseInt(cardIDStr, 10, 64)
	text := r.FormValue("text")

	if text == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	payload := map[string]interface{}{
		"text":       text,
		"user_email": user.Email,
	}

	url := fmt.Sprintf("%s/api/v1/boards/%d/cards/%d/comments", s.boardServiceURL, boardID, cardID)
	code, err := s.callBackend("POST", url, uid, payload, nil)
	if err != nil || code != http.StatusCreated {
		log.Printf("Failed to create comment: %v, code: %d", err, code)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	// Fetch updated comments list
	var comments []Comment
	s.callBackend("GET", url, uid, nil, &comments)

	data := map[string]interface{}{
		"Comments": comments,
		"BoardID":  boardID,
		"Card":     Card{ID: cardID},
	}
	s.render(w, "board", "comments-list-fragment", data)
}

func (s *webServer) handleNotificationsGet(w http.ResponseWriter, r *http.Request) {
	user, uid := s.getLoggedUser(r)
	if user == nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	var notifications []Notification
	url := fmt.Sprintf("%s/api/v1/notifications?user_id=%d", s.notificationServiceURL, uid)
	code, err := s.callBackend("GET", url, uid, nil, &notifications)
	if err != nil || code != http.StatusOK {
		log.Printf("Failed to fetch notifications: %v, code: %d", err, code)
		notifications = []Notification{}
	}

	unreadCount := 0
	for _, n := range notifications {
		if !n.IsRead {
			unreadCount++
		}
	}

	data := map[string]interface{}{
		"Notifications": notifications,
		"UnreadCount":   unreadCount,
	}

	if r.URL.Query().Get("list_only") == "true" {
		s.render(w, "notifications", "notifications-list-fragment", data)
		return
	}

	s.render(w, "notifications", "notifications-bell-fragment", data)
}

func (s *webServer) handleNotificationReadPost(w http.ResponseWriter, r *http.Request) {
	_, uid := s.getLoggedUser(r)
	idStr := chi.URLParam(r, "id")
	id, _ := strconv.ParseInt(idStr, 10, 64)

	url := fmt.Sprintf("%s/api/v1/notifications/%d/read", s.notificationServiceURL, id)
	s.callBackend("POST", url, uid, nil, nil)

	var notifications []Notification
	listURL := fmt.Sprintf("%s/api/v1/notifications?user_id=%d", s.notificationServiceURL, uid)
	s.callBackend("GET", listURL, uid, nil, &notifications)

	unreadCount := 0
	for _, n := range notifications {
		if !n.IsRead {
			unreadCount++
		}
	}

	data := map[string]interface{}{
		"Notifications": notifications,
		"UnreadCount":   unreadCount,
	}

	w.Header().Set("HX-Trigger", fmt.Sprintf(`{"updateUnreadCount": %d}`, unreadCount))
	s.render(w, "notifications", "notifications-list-fragment", data)
}

func (s *webServer) handleNotificationsClear(w http.ResponseWriter, r *http.Request) {
	_, uid := s.getLoggedUser(r)

	url := fmt.Sprintf("%s/api/v1/notifications?user_id=%d", s.notificationServiceURL, uid)
	s.callBackend("DELETE", url, uid, nil, nil)

	w.Header().Set("HX-Trigger", `{"updateUnreadCount": 0}`)

	data := map[string]interface{}{
		"Notifications": []Notification{},
		"UnreadCount":   0,
	}
	s.render(w, "notifications", "notifications-list-fragment", data)
}

func (s *webServer) handleBoardLiveSSE(w http.ResponseWriter, r *http.Request) {
	boardIDStr := chi.URLParam(r, "id")
	boardID, err := strconv.ParseInt(boardIDStr, 10, 64)
	if err != nil {
		http.Error(w, "Invalid Board ID", http.StatusBadRequest)
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming unsupported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	channel := "board_updates:" + strconv.FormatInt(boardID, 10)
	pubsub := s.rdb.Subscribe(r.Context(), channel)
	defer pubsub.Close()

	ch := pubsub.Channel()

	log.Printf("SSE client connected for board %d updates", boardID)

	// Send initial dummy event to establish connection
	fmt.Fprintf(w, "data: connected\n\n")
	flusher.Flush()

	for {
		select {
		case <-r.Context().Done():
			log.Printf("SSE client disconnected for board %d updates", boardID)
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}
			log.Printf("Received board update message from Redis: %s", msg.Payload)
			fmt.Fprintf(w, "data: %s\n\n", msg.Payload)
			flusher.Flush()
		}
	}
}

func (s *webServer) handleDeleteLabelInModal(w http.ResponseWriter, r *http.Request) {
	_, uid := s.getLoggedUser(r)
	boardIDStr := chi.URLParam(r, "id")
	boardID, _ := strconv.ParseInt(boardIDStr, 10, 64)
	cardIDStr := chi.URLParam(r, "card_id")
	cardID, _ := strconv.ParseInt(cardIDStr, 10, 64)
	labelIDStr := chi.URLParam(r, "label_id")
	labelID, _ := strconv.ParseInt(labelIDStr, 10, 64)

	url := fmt.Sprintf("%s/api/v1/boards/labels/%d?board_id=%d", s.boardServiceURL, labelID, boardID)
	s.callBackend("DELETE", url, uid, nil, nil)

	r.Method = "GET"
	r.URL.Path = fmt.Sprintf("/boards/%d/cards/%d/edit", boardID, cardID)
	s.handleEditCardGet(w, r)
}

func (s *webServer) handleCreateLabelInModal(w http.ResponseWriter, r *http.Request) {
	_, uid := s.getLoggedUser(r)
	boardIDStr := chi.URLParam(r, "id")
	boardID, _ := strconv.ParseInt(boardIDStr, 10, 64)
	cardIDStr := chi.URLParam(r, "card_id")
	cardID, _ := strconv.ParseInt(cardIDStr, 10, 64)

	var payload struct {
		Name  string `json:"name"`
		Color string `json:"color"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err == nil && payload.Name != "" {
		url := fmt.Sprintf("%s/api/v1/boards/%d/labels", s.boardServiceURL, boardID)
		s.callBackend("POST", url, uid, payload, nil)
	}

	r.Method = "GET"
	r.URL.Path = fmt.Sprintf("/boards/%d/cards/%d/edit", boardID, cardID)
	s.handleEditCardGet(w, r)
}

func (s *webServer) handleBoardMembersGet(w http.ResponseWriter, r *http.Request) {
	user, uid := s.getLoggedUser(r)
	if user == nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	boardIDStr := chi.URLParam(r, "id")
	boardID, _ := strconv.ParseInt(boardIDStr, 10, 64)

	var board Board
	boardURL := fmt.Sprintf("%s/api/v1/boards/%d", s.boardServiceURL, boardID)
	s.callBackend("GET", boardURL, uid, nil, &board)

	var members []BoardMember
	membersURL := fmt.Sprintf("%s/api/v1/boards/%d/members", s.boardServiceURL, boardID)
	s.callBackend("GET", membersURL, uid, nil, &members)

	var allUsers []User
	usersURL := fmt.Sprintf("%s/api/v1/users", s.userServiceURL)
	s.callBackend("GET", usersURL, uid, nil, &allUsers)

	data := map[string]interface{}{
		"Board":    board,
		"Members":  members,
		"Users":    allUsers,
		"IsOwner":  board.OwnerID == user.ID,
		"LoggedUI": user.ID,
		"UserMap":  s.getUserMap(uid),
	}

	s.render(w, "board", "members-modal", data)
}

func (s *webServer) handleBoardMemberAdd(w http.ResponseWriter, r *http.Request) {
	_, uid := s.getLoggedUser(r)
	boardIDStr := chi.URLParam(r, "id")
	boardID, _ := strconv.ParseInt(boardIDStr, 10, 64)

	targetUserIDStr := r.FormValue("user_id")
	targetUserID, _ := strconv.ParseInt(targetUserIDStr, 10, 64)
	role := r.FormValue("role")

	if targetUserID > 0 && role != "" {
		payload := map[string]interface{}{
			"user_id": targetUserID,
			"role":    role,
		}
		url := fmt.Sprintf("%s/api/v1/boards/%d/members", s.boardServiceURL, boardID)
		s.callBackend("POST", url, uid, payload, nil)
	}

	r.Method = "GET"
	r.URL.Path = fmt.Sprintf("/boards/%d/members", boardID)
	s.handleBoardMembersGet(w, r)
}

func (s *webServer) handleBoardMemberRemove(w http.ResponseWriter, r *http.Request) {
	_, uid := s.getLoggedUser(r)
	boardIDStr := chi.URLParam(r, "id")
	boardID, _ := strconv.ParseInt(boardIDStr, 10, 64)
	targetUserIDStr := chi.URLParam(r, "user_id")
	targetUserID, _ := strconv.ParseInt(targetUserIDStr, 10, 64)

	url := fmt.Sprintf("%s/api/v1/boards/%d/members/%d", s.boardServiceURL, boardID, targetUserID)
	s.callBackend("DELETE", url, uid, nil, nil)

	r.Method = "GET"
	r.URL.Path = fmt.Sprintf("/boards/%d/members", boardID)
	s.handleBoardMembersGet(w, r)
}

func (s *webServer) handleBoardArchive(w http.ResponseWriter, r *http.Request) {
	_, uid := s.getLoggedUser(r)
	boardIDStr := chi.URLParam(r, "id")
	boardID, _ := strconv.ParseInt(boardIDStr, 10, 64)

	url := fmt.Sprintf("%s/api/v1/boards/%d/archive", s.boardServiceURL, boardID)
	code, err := s.callBackend("POST", url, uid, nil, nil)
	if err != nil || code != http.StatusOK {
		http.Error(w, "Failed to archive board", http.StatusInternalServerError)
		return
	}

	w.Header().Set("HX-Redirect", "/dashboard")
	w.WriteHeader(http.StatusOK)
}

func (s *webServer) handleBoardRestore(w http.ResponseWriter, r *http.Request) {
	_, uid := s.getLoggedUser(r)
	boardIDStr := chi.URLParam(r, "id")
	boardID, _ := strconv.ParseInt(boardIDStr, 10, 64)

	url := fmt.Sprintf("%s/api/v1/boards/%d/restore", s.boardServiceURL, boardID)
	code, err := s.callBackend("POST", url, uid, nil, nil)
	if err != nil || code != http.StatusOK {
		http.Error(w, "Failed to restore board", http.StatusInternalServerError)
		return
	}

	w.Header().Set("HX-Redirect", "/dashboard")
	w.WriteHeader(http.StatusOK)
}

func (s *webServer) handleCardArchive(w http.ResponseWriter, r *http.Request) {
	user, uid := s.getLoggedUser(r)
	if user == nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	boardIDStr := chi.URLParam(r, "id")
	boardID, _ := strconv.ParseInt(boardIDStr, 10, 64)
	cardIDStr := chi.URLParam(r, "card_id")
	cardID, _ := strconv.ParseInt(cardIDStr, 10, 64)

	var card Card
	cardURL := fmt.Sprintf("%s/api/v1/cards/%d?board_id=%d", s.boardServiceURL, cardID, boardID)
	code, err := s.callBackend("GET", cardURL, uid, nil, &card)
	if err != nil || code != http.StatusOK {
		http.Error(w, "Card not found", http.StatusNotFound)
		return
	}

	var board Board
	boardURL := fmt.Sprintf("%s/api/v1/boards/%d", s.boardServiceURL, boardID)
	s.callBackend("GET", boardURL, uid, nil, &board)

	role := s.getUserRole(user.ID, board)
	if !s.hasCardAuthority(user.ID, role, card) {
		http.Error(w, "Unauthorized changes to tasks assigned to others", http.StatusForbidden)
		return
	}

	url := fmt.Sprintf("%s/api/v1/cards/%d/archive", s.boardServiceURL, cardID)
	code, err = s.callBackend("POST", url, uid, nil, nil)
	if err != nil || code != http.StatusOK {
		http.Error(w, "Failed to archive card", http.StatusInternalServerError)
		return
	}

	boardURL = fmt.Sprintf("%s/api/v1/boards/%d", s.boardServiceURL, boardID)
	s.callBackend("GET", boardURL, uid, nil, &board)

	data := map[string]interface{}{
		"User":  user,
		"Board": board,
	}
	s.render(w, "board", "board-workspace-fragment", data)
}

func (s *webServer) handleCardRestore(w http.ResponseWriter, r *http.Request) {
	user, uid := s.getLoggedUser(r)
	if user == nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	boardIDStr := chi.URLParam(r, "id")
	boardID, _ := strconv.ParseInt(boardIDStr, 10, 64)
	cardIDStr := chi.URLParam(r, "card_id")
	cardID, _ := strconv.ParseInt(cardIDStr, 10, 64)

	url := fmt.Sprintf("%s/api/v1/cards/%d/restore", s.boardServiceURL, cardID)
	code, err := s.callBackend("POST", url, uid, nil, nil)
	if err != nil || code != http.StatusOK {
		http.Error(w, "Failed to restore card", http.StatusInternalServerError)
		return
	}

	var board Board
	boardURL := fmt.Sprintf("%s/api/v1/boards/%d", s.boardServiceURL, boardID)
	s.callBackend("GET", boardURL, uid, nil, &board)

	data := map[string]interface{}{
		"User":  user,
		"Board": board,
	}
	s.render(w, "board", "board-workspace-fragment", data)
}

func (s *webServer) handleArchivedCardsGet(w http.ResponseWriter, r *http.Request) {
	user, uid := s.getLoggedUser(r)
	if user == nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	boardIDStr := chi.URLParam(r, "id")
	boardID, _ := strconv.ParseInt(boardIDStr, 10, 64)

	var cards []Card
	url := fmt.Sprintf("%s/api/v1/boards/%d/cards/archived", s.boardServiceURL, boardID)
	code, err := s.callBackend("GET", url, uid, nil, &cards)
	if err != nil || code != http.StatusOK {
		cards = []Card{}
	}

	data := map[string]interface{}{
		"BoardID":       boardID,
		"ArchivedCards": cards,
	}
	s.render(w, "board", "archived-cards-modal", data)
}

func (s *webServer) handleBoardCalendarGet(w http.ResponseWriter, r *http.Request) {
	user, uid := s.getLoggedUser(r)
	if user == nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	boardIDStr := chi.URLParam(r, "id")
	boardID, _ := strconv.ParseInt(boardIDStr, 10, 64)

	var board Board
	boardURL := fmt.Sprintf("%s/api/v1/boards/%d", s.boardServiceURL, boardID)
	code, err := s.callBackend("GET", boardURL, uid, nil, &board)

	if err != nil || code != http.StatusOK {
		http.Redirect(w, r, "/dashboard", http.StatusSeeOther)
		return
	}

	var labels []Label
	labelsURL := fmt.Sprintf("%s/api/v1/boards/%d/labels", s.boardServiceURL, boardID)
	s.callBackend("GET", labelsURL, uid, nil, &labels)

	csrf := s.getCSRFToken(w, r)
	data := map[string]interface{}{
		"CSRFToken": csrf,
		"User":      user,
		"Board":     board,
		"Labels":    labels,
	}

	s.render(w, "calendar", "layout", data)
}

func (s *webServer) handleSearchGet(w http.ResponseWriter, r *http.Request) {
	_, uid := s.getLoggedUser(r)
	query := r.URL.Query().Get("q")
	if query == "" {
		w.Write([]byte(""))
		return
	}

	var results struct {
		Boards   []Board   `json:"boards"`
		Cards    []Card    `json:"cards"`
		Comments []Comment `json:"comments"`
	}

	searchURL := fmt.Sprintf("%s/api/v1/search?q=%s", s.boardServiceURL, url.QueryEscape(query))
	code, err := s.callBackend("GET", searchURL, uid, nil, &results)
	if err != nil || code != http.StatusOK {
		w.Write([]byte(`<div style="padding: 1rem; color: #ef4444;">Search failed</div>`))
		return
	}

	s.render(w, "search-results", "search_results.html", results)
}

func (s *webServer) handleBoardAnalyticsGet(w http.ResponseWriter, r *http.Request) {
	user, uid := s.getLoggedUser(r)
	if user == nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	boardIDStr := chi.URLParam(r, "id")
	boardID, _ := strconv.ParseInt(boardIDStr, 10, 64)

	var board Board
	boardURL := fmt.Sprintf("%s/api/v1/boards/%d", s.boardServiceURL, boardID)
	code, err := s.callBackend("GET", boardURL, uid, nil, &board)

	if err != nil || code != http.StatusOK {
		http.Redirect(w, r, "/dashboard", http.StatusSeeOther)
		return
	}

	var history []CardHistory
	historyURL := fmt.Sprintf("%s/api/v1/boards/%d/history", s.boardServiceURL, boardID)
	s.callBackend("GET", historyURL, uid, nil, &history)

	csrf := s.getCSRFToken(w, r)
	data := map[string]interface{}{
		"CSRFToken": csrf,
		"User":      user,
		"Board":     board,
		"History":   history,
	}

	s.render(w, "analytics", "layout", data)
}

func (s *webServer) handleMyTasksGet(w http.ResponseWriter, r *http.Request) {
	user, uid := s.getLoggedUser(r)
	if user == nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	var cards []Card
	url := fmt.Sprintf("%s/api/v1/cards/assigned", s.boardServiceURL)
	code, err := s.callBackend("GET", url, uid, nil, &cards)
	if err != nil || code != http.StatusOK {
		cards = []Card{}
	}

	csrf := s.getCSRFToken(w, r)
	data := map[string]interface{}{
		"CSRFToken": csrf,
		"User":      user,
		"Cards":     cards,
	}

	s.render(w, "my-tasks", "layout", data)
}

func (s *webServer) getUserMap(uid int64) map[int64]string {
	var users []User
	usersURL := fmt.Sprintf("%s/api/v1/users", s.userServiceURL)
	s.callBackend("GET", usersURL, uid, nil, &users)

	userMap := make(map[int64]string)
	for _, u := range users {
		userMap[u.ID] = u.Email
	}
	return userMap
}

func (s *webServer) getUserRole(userID int64, board Board) string {
	if board.OwnerID == userID {
		return "owner"
	}
	for _, m := range board.Members {
		if m.UserID == userID {
			return m.Role
		}
	}
	return "none"
}

func (s *webServer) hasCardAuthority(userID int64, role string, card Card) bool {
	if role == "owner" || role == "admin" {
		return true
	}
	if card.AssignedUserID == nil || *card.AssignedUserID == userID {
		return true
	}
	return false
}
