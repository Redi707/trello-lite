package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/user/trello-lite/board-service/repository"
	"github.com/user/trello-lite/board-service/service"
)

type BoardHandler struct {
	svc service.BoardService
}

func NewBoardHandler(svc service.BoardService) *BoardHandler {
	return &BoardHandler{svc: svc}
}

func getUserID(r *http.Request) (int64, error) {
	val := r.Header.Get("X-User-ID")
	if val == "" {
		return 0, errors.New("missing X-User-ID header")
	}
	id, err := strconv.ParseInt(val, 10, 64)
	if err != nil {
		return 0, errors.New("invalid X-User-ID header")
	}
	return id, nil
}

// Boards CRUD
func (h *BoardHandler) HandleBoards(w http.ResponseWriter, r *http.Request) {
	uid, err := getUserID(r)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"error": "Unauthorized: missing or invalid user session"}`))
		return
	}

	w.Header().Set("Content-Type", "application/json")

	if r.Method == http.MethodGet {
		boards, err := h.svc.GetBoards(r.Context(), uid)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			w.Write([]byte(`{"error": "Failed to fetch boards"}`))
			return
		}
		json.NewEncoder(w).Encode(boards)
		return
	}

	if r.Method == http.MethodPost {
		var req struct {
			Title string `json:"title"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Title == "" {
			w.WriteHeader(http.StatusBadRequest)
			w.Write([]byte(`{"error": "Invalid request: title is required"}`))
			return
		}

		b, err := h.svc.CreateBoard(r.Context(), uid, req.Title)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			w.Write([]byte(`{"error": "Failed to create board"}`))
			return
		}
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(b)
		return
	}

	w.WriteHeader(http.StatusMethodNotAllowed)
}

func (h *BoardHandler) HandleBoardDetail(w http.ResponseWriter, r *http.Request) {
	uid, err := getUserID(r)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"error": "Unauthorized"}`))
		return
	}

	idStr := r.PathValue("id")
	boardID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error": "Invalid board ID"}`))
		return
	}

	w.Header().Set("Content-Type", "application/json")

	b, err := h.svc.GetBoardDetail(r.Context(), uid, boardID)
	if err != nil {
		if errors.Is(err, service.ErrUnauthorized) {
			w.WriteHeader(http.StatusForbidden)
			w.Write([]byte(`{"error": "Forbidden: you do not own this board"}`))
			return
		}
		if errors.Is(err, repository.ErrNotFound) {
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`{"error": "Board not found"}`))
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error": "Failed to fetch board details"}`))
		return
	}

	json.NewEncoder(w).Encode(b)
}

// Lists CRUD
func (h *BoardHandler) CreateList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error": "Method Not Allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	uid, err := getUserID(r)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"error": "Unauthorized"}`))
		return
	}

	var req struct {
		BoardID  int64  `json:"board_id"`
		Title    string `json:"title"`
		Position int    `json:"position"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.BoardID == 0 || req.Title == "" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error": "Invalid payload: board_id and title are required"}`))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	l, err := h.svc.CreateList(r.Context(), uid, req.BoardID, req.Title, req.Position)
	if err != nil {
		if errors.Is(err, service.ErrUnauthorized) {
			w.WriteHeader(http.StatusForbidden)
			w.Write([]byte(`{"error": "Forbidden: board ownership verification failed"}`))
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error": "Failed to create list"}`))
		return
	}

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(l)
}

// Cards CRUD
type CardPayload struct {
	BoardID        int64      `json:"board_id"`
	ListID         int64      `json:"list_id"`
	Title          string     `json:"title"`
	Description    string     `json:"description"`
	Position       int        `json:"position"`
	DueDate        *time.Time `json:"due_date"`
	AssignedUserID *int64     `json:"assigned_user_id"`
	Priority       string     `json:"priority"`
}

func (h *BoardHandler) CreateCard(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error": "Method Not Allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	uid, err := getUserID(r)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"error": "Unauthorized"}`))
		return
	}

	var req CardPayload
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.BoardID == 0 || req.ListID == 0 || req.Title == "" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error": "Invalid payload: board_id, list_id, and title are required"}`))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	c, err := h.svc.CreateCard(r.Context(), uid, req.BoardID, req.ListID, req.Title, req.Description, req.Position, req.DueDate, req.AssignedUserID, req.Priority)
	if err != nil {
		if errors.Is(err, service.ErrUnauthorized) {
			w.WriteHeader(http.StatusForbidden)
			w.Write([]byte(`{"error": "Forbidden"}`))
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error": "Failed to create card"}`))
		return
	}

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(c)
}

func (h *BoardHandler) GetCard(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, `{"error": "Method Not Allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	uid, err := getUserID(r)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"error": "Unauthorized"}`))
		return
	}

	cardIDStr := r.PathValue("card_id")
	cardID, err := strconv.ParseInt(cardIDStr, 10, 64)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error": "Invalid card ID"}`))
		return
	}

	boardIDStr := r.URL.Query().Get("board_id")
	boardID, err := strconv.ParseInt(boardIDStr, 10, 64)
	if err != nil || boardID == 0 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error": "Invalid board_id query parameter"}`))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	c, err := h.svc.GetCardByID(r.Context(), uid, boardID, cardID)
	if err != nil {
		if errors.Is(err, service.ErrUnauthorized) {
			w.WriteHeader(http.StatusForbidden)
			w.Write([]byte(`{"error": "Forbidden"}`))
			return
		}
		if errors.Is(err, repository.ErrNotFound) {
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`{"error": "Card not found"}`))
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error": "Failed to fetch card"}`))
		return
	}

	json.NewEncoder(w).Encode(c)
}

func (h *BoardHandler) UpdateCard(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		http.Error(w, `{"error": "Method Not Allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	uid, err := getUserID(r)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"error": "Unauthorized"}`))
		return
	}

	cardIDStr := r.PathValue("card_id")
	cardID, err := strconv.ParseInt(cardIDStr, 10, 64)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error": "Invalid card ID"}`))
		return
	}

	var req CardPayload
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.BoardID == 0 || req.ListID == 0 || req.Title == "" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error": "Invalid payload"}`))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	c, err := h.svc.UpdateCard(r.Context(), uid, req.BoardID, cardID, req.ListID, req.Title, req.Description, req.Position, req.DueDate, req.AssignedUserID, req.Priority)
	if err != nil {
		if errors.Is(err, service.ErrUnauthorized) {
			w.WriteHeader(http.StatusForbidden)
			w.Write([]byte(`{"error": "Forbidden"}`))
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error": "Failed to update card"}`))
		return
	}

	json.NewEncoder(w).Encode(c)
}

func (h *BoardHandler) DeleteCard(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		http.Error(w, `{"error": "Method Not Allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	uid, err := getUserID(r)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"error": "Unauthorized"}`))
		return
	}

	cardIDStr := r.PathValue("card_id")
	cardID, err := strconv.ParseInt(cardIDStr, 10, 64)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error": "Invalid card ID"}`))
		return
	}

	boardIDStr := r.URL.Query().Get("board_id")
	boardID, err := strconv.ParseInt(boardIDStr, 10, 64)
	if err != nil || boardID == 0 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error": "Invalid board_id query parameter"}`))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	err = h.svc.DeleteCard(r.Context(), uid, boardID, cardID)
	if err != nil {
		if errors.Is(err, service.ErrUnauthorized) {
			w.WriteHeader(http.StatusForbidden)
			w.Write([]byte(`{"error": "Forbidden"}`))
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error": "Failed to delete card"}`))
		return
	}

	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"message": "Card deleted successfully"}`))
}

func (h *BoardHandler) ReorderCards(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error": "Method Not Allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	uid, err := getUserID(r)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"error": "Unauthorized"}`))
		return
	}

	listIDStr := r.PathValue("list_id")
	listID, err := strconv.ParseInt(listIDStr, 10, 64)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error": "Invalid list ID"}`))
		return
	}

	var req struct {
		BoardID int64   `json:"board_id"`
		CardIDs []int64 `json:"card_ids"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.BoardID == 0 {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error": "Invalid payload: board_id is required"}`))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	err = h.svc.ReorderCards(r.Context(), uid, req.BoardID, listID, req.CardIDs)
	if err != nil {
		if errors.Is(err, service.ErrUnauthorized) {
			w.WriteHeader(http.StatusForbidden)
			w.Write([]byte(`{"error": "Forbidden"}`))
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error": "Failed to reorder cards"}`))
		return
	}

	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"message": "Cards reordered successfully"}`))
}

func (h *BoardHandler) CreateComment(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error": "Method Not Allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	uid, err := getUserID(r)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"error": "Unauthorized"}`))
		return
	}

	boardIDStr := r.PathValue("id")
	boardID, err := strconv.ParseInt(boardIDStr, 10, 64)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error": "Invalid board ID"}`))
		return
	}

	cardIDStr := r.PathValue("card_id")
	cardID, err := strconv.ParseInt(cardIDStr, 10, 64)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error": "Invalid card ID"}`))
		return
	}

	var req struct {
		Text      string `json:"text"`
		UserEmail string `json:"user_email"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Text == "" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error": "Invalid request: text is required"}`))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	comment, err := h.svc.CreateComment(r.Context(), uid, boardID, cardID, uid, req.UserEmail, req.Text)
	if err != nil {
		if errors.Is(err, service.ErrUnauthorized) {
			w.WriteHeader(http.StatusForbidden)
			w.Write([]byte(`{"error": "Forbidden"}`))
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error": "Failed to create comment"}`))
		return
	}

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(comment)
}

func (h *BoardHandler) GetComments(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, `{"error": "Method Not Allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	uid, err := getUserID(r)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"error": "Unauthorized"}`))
		return
	}

	boardIDStr := r.PathValue("id")
	boardID, err := strconv.ParseInt(boardIDStr, 10, 64)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error": "Invalid board ID"}`))
		return
	}

	cardIDStr := r.PathValue("card_id")
	cardID, err := strconv.ParseInt(cardIDStr, 10, 64)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error": "Invalid card ID"}`))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	comments, err := h.svc.GetCommentsByCard(r.Context(), uid, boardID, cardID)
	if err != nil {
		if errors.Is(err, service.ErrUnauthorized) {
			w.WriteHeader(http.StatusForbidden)
			w.Write([]byte(`{"error": "Forbidden"}`))
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error": "Failed to fetch comments"}`))
		return
	}

	json.NewEncoder(w).Encode(comments)
}

func (h *BoardHandler) ArchiveBoard(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error": "Method Not Allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	uid, err := getUserID(r)
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	boardIDStr := r.PathValue("id")
	boardID, _ := strconv.ParseInt(boardIDStr, 10, 64)

	w.Header().Set("Content-Type", "application/json")
	if err := h.svc.ArchiveBoard(r.Context(), uid, boardID); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(fmt.Sprintf(`{"error": "%s"}`, err.Error())))
		return
	}
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"message": "Board archived"}`))
}

func (h *BoardHandler) RestoreBoard(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error": "Method Not Allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	uid, err := getUserID(r)
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	boardIDStr := r.PathValue("id")
	boardID, _ := strconv.ParseInt(boardIDStr, 10, 64)

	w.Header().Set("Content-Type", "application/json")
	if err := h.svc.RestoreBoard(r.Context(), uid, boardID); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(fmt.Sprintf(`{"error": "%s"}`, err.Error())))
		return
	}
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"message": "Board restored"}`))
}

func (h *BoardHandler) GetArchivedBoards(w http.ResponseWriter, r *http.Request) {
	uid, err := getUserID(r)
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	boards, err := h.svc.GetArchivedBoards(r.Context(), uid)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	json.NewEncoder(w).Encode(boards)
}

func (h *BoardHandler) ArchiveCard(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error": "Method Not Allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	uid, err := getUserID(r)
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	cardIDStr := r.PathValue("card_id")
	cardID, _ := strconv.ParseInt(cardIDStr, 10, 64)

	w.Header().Set("Content-Type", "application/json")
	if err := h.svc.ArchiveCard(r.Context(), uid, 0, cardID); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(fmt.Sprintf(`{"error": "%s"}`, err.Error())))
		return
	}
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"message": "Card archived"}`))
}

func (h *BoardHandler) RestoreCard(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error": "Method Not Allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	uid, err := getUserID(r)
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	cardIDStr := r.PathValue("card_id")
	cardID, _ := strconv.ParseInt(cardIDStr, 10, 64)

	w.Header().Set("Content-Type", "application/json")
	if err := h.svc.RestoreCard(r.Context(), uid, 0, cardID); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(fmt.Sprintf(`{"error": "%s"}`, err.Error())))
		return
	}
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"message": "Card restored"}`))
}

func (h *BoardHandler) GetArchivedCards(w http.ResponseWriter, r *http.Request) {
	uid, err := getUserID(r)
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	boardIDStr := r.PathValue("id")
	boardID, _ := strconv.ParseInt(boardIDStr, 10, 64)

	w.Header().Set("Content-Type", "application/json")
	cards, err := h.svc.GetArchivedCards(r.Context(), uid, boardID)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	json.NewEncoder(w).Encode(cards)
}

func (h *BoardHandler) GetAssignedCards(w http.ResponseWriter, r *http.Request) {
	uid, err := getUserID(r)
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	cards, err := h.svc.GetAssignedCards(r.Context(), uid)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	json.NewEncoder(w).Encode(cards)
}

func (h *BoardHandler) GetLabels(w http.ResponseWriter, r *http.Request) {
	uid, err := getUserID(r)
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	boardIDStr := r.PathValue("id")
	boardID, _ := strconv.ParseInt(boardIDStr, 10, 64)

	w.Header().Set("Content-Type", "application/json")
	labels, err := h.svc.GetLabels(r.Context(), uid, boardID)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	json.NewEncoder(w).Encode(labels)
}

func (h *BoardHandler) CreateLabel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error": "Method Not Allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	uid, err := getUserID(r)
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	boardIDStr := r.PathValue("id")
	boardID, _ := strconv.ParseInt(boardIDStr, 10, 64)

	var req struct {
		Name  string `json:"name"`
		Color string `json:"color"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Name == "" || req.Color == "" {
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error": "Invalid payload"}`))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	l, err := h.svc.CreateLabel(r.Context(), uid, boardID, req.Name, req.Color)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	json.NewEncoder(w).Encode(l)
}

func (h *BoardHandler) DeleteLabel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		http.Error(w, `{"error": "Method Not Allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	uid, err := getUserID(r)
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	labelIDStr := r.PathValue("label_id")
	labelID, _ := strconv.ParseInt(labelIDStr, 10, 64)

	w.Header().Set("Content-Type", "application/json")
	if err := h.svc.DeleteLabel(r.Context(), uid, 0, labelID); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"message": "Label deleted"}`))
}

func (h *BoardHandler) AddLabelToCard(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error": "Method Not Allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	uid, err := getUserID(r)
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	cardIDStr := r.PathValue("card_id")
	cardID, _ := strconv.ParseInt(cardIDStr, 10, 64)
	labelIDStr := r.PathValue("label_id")
	labelID, _ := strconv.ParseInt(labelIDStr, 10, 64)

	w.Header().Set("Content-Type", "application/json")
	if err := h.svc.AddLabelToCard(r.Context(), uid, 0, cardID, labelID); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"message": "Label added to card"}`))
}

func (h *BoardHandler) RemoveLabelFromCard(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		http.Error(w, `{"error": "Method Not Allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	uid, err := getUserID(r)
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	cardIDStr := r.PathValue("card_id")
	cardID, _ := strconv.ParseInt(cardIDStr, 10, 64)
	labelIDStr := r.PathValue("label_id")
	labelID, _ := strconv.ParseInt(labelIDStr, 10, 64)

	w.Header().Set("Content-Type", "application/json")
	if err := h.svc.RemoveLabelFromCard(r.Context(), uid, 0, cardID, labelID); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"message": "Label removed from card"}`))
}

func (h *BoardHandler) AddBoardMember(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error": "Method Not Allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	uid, err := getUserID(r)
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	boardIDStr := r.PathValue("id")
	boardID, _ := strconv.ParseInt(boardIDStr, 10, 64)

	var req struct {
		UserID int64  `json:"user_id"`
		Role   string `json:"role"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.UserID == 0 || req.Role == "" {
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error": "Invalid payload"}`))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if err := h.svc.AddBoardMember(r.Context(), uid, boardID, req.UserID, req.Role); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"message": "Member added to board"}`))
}

func (h *BoardHandler) RemoveBoardMember(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		http.Error(w, `{"error": "Method Not Allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	uid, err := getUserID(r)
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	boardIDStr := r.PathValue("id")
	boardID, _ := strconv.ParseInt(boardIDStr, 10, 64)
	targetUserIDStr := r.PathValue("user_id")
	targetUserID, _ := strconv.ParseInt(targetUserIDStr, 10, 64)

	w.Header().Set("Content-Type", "application/json")
	if err := h.svc.RemoveBoardMember(r.Context(), uid, boardID, targetUserID); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"message": "Member removed from board"}`))
}

func (h *BoardHandler) GetBoardMembers(w http.ResponseWriter, r *http.Request) {
	uid, err := getUserID(r)
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	boardIDStr := r.PathValue("id")
	boardID, _ := strconv.ParseInt(boardIDStr, 10, 64)

	w.Header().Set("Content-Type", "application/json")
	members, err := h.svc.GetBoardMembers(r.Context(), uid, boardID)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	json.NewEncoder(w).Encode(members)
}

func (h *BoardHandler) Search(w http.ResponseWriter, r *http.Request) {
	uid, err := getUserID(r)
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	query := r.URL.Query().Get("q")
	if query == "" {
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(`{"error": "Query parameter 'q' is required"}`))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	boards, cards, comments, err := h.svc.Search(r.Context(), uid, query)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	response := map[string]interface{}{
		"boards":   boards,
		"cards":    cards,
		"comments": comments,
	}
	json.NewEncoder(w).Encode(response)
}

func (h *BoardHandler) GetCardHistory(w http.ResponseWriter, r *http.Request) {
	uid, err := getUserID(r)
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	boardIDStr := r.PathValue("id")
	boardID, _ := strconv.ParseInt(boardIDStr, 10, 64)

	w.Header().Set("Content-Type", "application/json")
	history, err := h.svc.GetCardHistory(r.Context(), uid, boardID)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	json.NewEncoder(w).Encode(history)
}

