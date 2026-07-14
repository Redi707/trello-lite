package model

import "time"

type Board struct {
	ID         int64         `json:"id"`
	OwnerID    int64         `json:"owner_id"`
	Title      string        `json:"title"`
	IsArchived bool          `json:"is_archived"`
	CreatedAt  time.Time     `json:"created_at"`
	Lists      []List        `json:"lists,omitempty"`   // populated on full board fetch
	Members    []BoardMember `json:"members,omitempty"` // populated on board detail
}

type List struct {
	ID        int64     `json:"id"`
	BoardID   int64     `json:"board_id"`
	Title     string    `json:"title"`
	Position  int       `json:"position"`
	CreatedAt time.Time `json:"created_at"`
	Cards     []Card    `json:"cards,omitempty"` // populated on full board fetch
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
	Priority       string     `json:"priority"` // "Low", "Medium", "High", "Critical"
	IsArchived     bool       `json:"is_archived"`
	CreatedAt      time.Time  `json:"created_at"`
	Labels         []Label    `json:"labels,omitempty"`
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

type Label struct {
	ID      int64  `json:"id"`
	BoardID int64  `json:"board_id"`
	Name    string `json:"name"`
	Color   string `json:"color"` // Hex or class color name
}

type BoardMember struct {
	BoardID int64  `json:"board_id"`
	UserID  int64  `json:"user_id"`
	Email   string `json:"email,omitempty"`
	Role    string `json:"role"` // "owner", "member", "guest"
}

type CardHistory struct {
	ID        int64      `json:"id"`
	CardID    int64      `json:"card_id"`
	ListID    int64      `json:"list_id"`
	ListTitle string     `json:"list_title,omitempty"`
	EnteredAt time.Time  `json:"entered_at"`
	LeftAt    *time.Time `json:"left_at,omitempty"`
}
