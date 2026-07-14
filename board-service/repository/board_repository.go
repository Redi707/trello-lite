package repository

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	_ "github.com/glebarez/go-sqlite"
	"github.com/user/trello-lite/board-service/model"
)

var (
	ErrNotFound      = errors.New("resource not found")
	ErrUnauthorized  = errors.New("unauthorized board access")
)

type BoardRepository interface {
	Init() error
	
	// Boards
	CreateBoard(ownerID int64, title string) (*model.Board, error)
	GetBoards(ownerID int64) ([]model.Board, error)
	GetBoardByID(ownerID int64, boardID int64) (*model.Board, error)
	VerifyBoardOwner(ownerID int64, boardID int64) (bool, error)
	ArchiveBoard(boardID int64) error
	RestoreBoard(boardID int64) error
	GetArchivedBoards(ownerID int64) ([]model.Board, error)
	
	// Lists
	CreateList(boardID int64, title string, position int) (*model.List, error)
	GetLists(boardID int64) ([]model.List, error)
	
	// Cards
	CreateCard(listID int64, title, description string, position int, dueDate *time.Time, assignedUserID *int64, priority string) (*model.Card, error)
	UpdateCard(cardID int64, listID int64, title, description string, position int, dueDate *time.Time, assignedUserID *int64, priority string) (*model.Card, error)
	GetCardByID(cardID int64) (*model.Card, error)
	GetCardsByList(listID int64) ([]model.Card, error)
	DeleteCard(cardID int64) error
	ReorderCards(listID int64, cardIDs []int64) error
	ArchiveCard(cardID int64) error
	RestoreCard(cardID int64) error
	GetArchivedCards(boardID int64) ([]model.Card, error)
	GetAssignedCards(userID int64) ([]model.Card, error)
	
	// Comments
	CreateComment(cardID int64, userID int64, userEmail string, text string) (*model.Comment, error)
	GetCommentsByCard(cardID int64) ([]model.Comment, error)

	// Labels
	CreateLabel(boardID int64, name, color string) (*model.Label, error)
	GetLabels(boardID int64) ([]model.Label, error)
	DeleteLabel(labelID int64) error
	AddLabelToCard(cardID, labelID int64) error
	RemoveLabelFromCard(cardID, labelID int64) error
	GetCardLabels(cardID int64) ([]model.Label, error)

	// Board Members & Roles
	AddBoardMember(boardID, userID int64, role string) error
	RemoveBoardMember(boardID, userID int64) error
	GetBoardMembers(boardID int64) ([]model.BoardMember, error)
	GetBoardMemberRole(boardID, userID int64) (string, error)

	// Search
	Search(userID int64, query string) ([]model.Board, []model.Card, []model.Comment, error)

	// Card History / Analytics
	LogCardMovement(cardID int64, fromListID, toListID int64) error
	GetCardHistory(boardID int64) ([]model.CardHistory, error)
	GetBoardIDByCardID(cardID int64) (int64, error)
	GetBoardIDByLabelID(labelID int64) (int64, error)
}

type sqliteBoardRepository struct {
	db *sql.DB
}

func NewSQLiteBoardRepository(dbPath string) (BoardRepository, error) {
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}
	return &sqliteBoardRepository{db: db}, nil
}

func addColumnIfNotExists(db *sql.DB, tableName, columnName, colDefinition string) {
	query := fmt.Sprintf("PRAGMA table_info(%s)", tableName)
	rows, err := db.Query(query)
	if err != nil {
		return
	}
	defer rows.Close()

	exists := false
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dfltVal interface{}
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dfltVal, &pk); err == nil {
			if name == columnName {
				exists = true
				break
			}
		}
	}

	if !exists {
		alterQuery := fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", tableName, columnName, colDefinition)
		_, _ = db.Exec(alterQuery)
	}
}

func (r *sqliteBoardRepository) Init() error {
	queries := []string{
		`CREATE TABLE IF NOT EXISTS boards (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			owner_id INTEGER NOT NULL,
			title TEXT NOT NULL,
			is_archived INTEGER DEFAULT 0 NOT NULL,
			created_at DATETIME NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS lists (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			board_id INTEGER NOT NULL,
			title TEXT NOT NULL,
			position INTEGER NOT NULL,
			created_at DATETIME NOT NULL,
			FOREIGN KEY(board_id) REFERENCES boards(id) ON DELETE CASCADE
		);`,
		`CREATE TABLE IF NOT EXISTS cards (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			list_id INTEGER NOT NULL,
			title TEXT NOT NULL,
			description TEXT NOT NULL,
			position INTEGER NOT NULL,
			due_date DATETIME,
			created_at DATETIME NOT NULL,
			assigned_user_id INTEGER,
			priority TEXT DEFAULT 'Medium' NOT NULL,
			is_archived INTEGER DEFAULT 0 NOT NULL,
			FOREIGN KEY(list_id) REFERENCES lists(id) ON DELETE CASCADE
		);`,
		`CREATE TABLE IF NOT EXISTS comments (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			card_id INTEGER NOT NULL,
			user_id INTEGER NOT NULL,
			user_email TEXT NOT NULL,
			text TEXT NOT NULL,
			created_at DATETIME NOT NULL,
			FOREIGN KEY(card_id) REFERENCES cards(id) ON DELETE CASCADE
		);`,
		`CREATE TABLE IF NOT EXISTS labels (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			board_id INTEGER NOT NULL,
			name TEXT NOT NULL,
			color TEXT NOT NULL,
			FOREIGN KEY(board_id) REFERENCES boards(id) ON DELETE CASCADE
		);`,
		`CREATE TABLE IF NOT EXISTS card_labels (
			card_id INTEGER NOT NULL,
			label_id INTEGER NOT NULL,
			PRIMARY KEY (card_id, label_id),
			FOREIGN KEY(card_id) REFERENCES cards(id) ON DELETE CASCADE,
			FOREIGN KEY(label_id) REFERENCES labels(id) ON DELETE CASCADE
		);`,
		`CREATE TABLE IF NOT EXISTS board_members (
			board_id INTEGER NOT NULL,
			user_id INTEGER NOT NULL,
			role TEXT NOT NULL,
			PRIMARY KEY (board_id, user_id),
			FOREIGN KEY(board_id) REFERENCES boards(id) ON DELETE CASCADE
		);`,
		`CREATE TABLE IF NOT EXISTS card_history (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			card_id INTEGER NOT NULL,
			list_id INTEGER NOT NULL,
			entered_at DATETIME NOT NULL,
			left_at DATETIME,
			FOREIGN KEY(card_id) REFERENCES cards(id) ON DELETE CASCADE
		);`,
	}

	for _, q := range queries {
		if _, err := r.db.Exec(q); err != nil {
			return err
		}
	}

	// Schema migration for existing card table
	_, _ = r.db.Exec("ALTER TABLE cards ADD COLUMN assigned_user_id INTEGER;")
	addColumnIfNotExists(r.db, "boards", "is_archived", "INTEGER DEFAULT 0 NOT NULL")
	addColumnIfNotExists(r.db, "cards", "is_archived", "INTEGER DEFAULT 0 NOT NULL")
	addColumnIfNotExists(r.db, "cards", "priority", "TEXT DEFAULT 'Medium' NOT NULL")

	return nil
}

func parseTime(val string) time.Time {
	if val == "" {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339, val)
	if err == nil {
		return t
	}
	t, err = time.Parse("2006-01-02 15:04:05.999999999-07:00", val)
	if err == nil {
		return t
	}
	return time.Time{}
}

func (r *sqliteBoardRepository) CreateBoard(ownerID int64, title string) (*model.Board, error) {
	tx, err := r.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	query := `INSERT INTO boards (owner_id, title, is_archived, created_at) VALUES (?, ?, 0, ?)`
	now := time.Now()
	res, err := tx.Exec(query, ownerID, title, now)
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}

	// Insert owner into board_members
	memberQuery := `INSERT INTO board_members (board_id, user_id, role) VALUES (?, ?, 'owner')`
	_, err = tx.Exec(memberQuery, id, ownerID)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return &model.Board{
		ID:         id,
		OwnerID:    ownerID,
		Title:      title,
		IsArchived: false,
		CreatedAt:  now,
	}, nil
}

func (r *sqliteBoardRepository) GetBoards(ownerID int64) ([]model.Board, error) {
	query := `
		SELECT DISTINCT b.id, b.owner_id, b.title, b.is_archived, b.created_at 
		FROM boards b 
		LEFT JOIN board_members bm ON b.id = bm.board_id 
		WHERE (b.owner_id = ? OR bm.user_id = ?) AND b.is_archived = 0
		ORDER BY b.created_at DESC`
	rows, err := r.db.Query(query, ownerID, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var boards []model.Board
	for rows.Next() {
		var b model.Board
		var isArchivedInt int
		var createdAtStr string
		if err := rows.Scan(&b.ID, &b.OwnerID, &b.Title, &isArchivedInt, &createdAtStr); err != nil {
			return nil, err
		}
		b.IsArchived = isArchivedInt == 1
		b.CreatedAt = parseTime(createdAtStr)
		boards = append(boards, b)
	}
	return boards, nil
}

func (r *sqliteBoardRepository) GetBoardByID(ownerID int64, boardID int64) (*model.Board, error) {
	query := `
		SELECT b.id, b.owner_id, b.title, b.is_archived, b.created_at 
		FROM boards b 
		LEFT JOIN board_members bm ON b.id = bm.board_id 
		WHERE b.id = ? AND (b.owner_id = ? OR bm.user_id = ?)
		LIMIT 1`
	row := r.db.QueryRow(query, boardID, ownerID, ownerID)

	var b model.Board
	var createdAtStr string
	var isArchivedInt int
	err := row.Scan(&b.ID, &b.OwnerID, &b.Title, &isArchivedInt, &createdAtStr)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	b.IsArchived = isArchivedInt == 1
	b.CreatedAt = parseTime(createdAtStr)
	return &b, nil
}

func (r *sqliteBoardRepository) VerifyBoardOwner(ownerID int64, boardID int64) (bool, error) {
	query := `
		SELECT COUNT(*) 
		FROM boards b 
		LEFT JOIN board_members bm ON b.id = bm.board_id 
		WHERE b.id = ? AND (b.owner_id = ? OR bm.user_id = ?)`
	var count int
	err := r.db.QueryRow(query, boardID, ownerID, ownerID).Scan(&count)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func (r *sqliteBoardRepository) CreateList(boardID int64, title string, position int) (*model.List, error) {
	query := `INSERT INTO lists (board_id, title, position, created_at) VALUES (?, ?, ?, ?)`
	now := time.Now()
	res, err := r.db.Exec(query, boardID, title, position, now)
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return &model.List{
		ID:        id,
		BoardID:   boardID,
		Title:     title,
		Position:  position,
		CreatedAt: now,
	}, nil
}

func (r *sqliteBoardRepository) GetLists(boardID int64) ([]model.List, error) {
	query := `SELECT id, board_id, title, position, created_at FROM lists WHERE board_id = ? ORDER BY position ASC`
	rows, err := r.db.Query(query, boardID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var lists []model.List
	for rows.Next() {
		var l model.List
		var createdAtStr string
		if err := rows.Scan(&l.ID, &l.BoardID, &l.Title, &l.Position, &createdAtStr); err != nil {
			return nil, err
		}
		l.CreatedAt = parseTime(createdAtStr)
		lists = append(lists, l)
	}
	return lists, nil
}

func (r *sqliteBoardRepository) CreateCard(listID int64, title, description string, position int, dueDate *time.Time, assignedUserID *int64, priority string) (*model.Card, error) {
	if priority == "" {
		priority = "Medium"
	}
	query := `INSERT INTO cards (list_id, title, description, position, due_date, created_at, assigned_user_id, priority, is_archived) VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0)`
	now := time.Now()
	
	var dueDateVal interface{}
	if dueDate != nil {
		dueDateVal = *dueDate
	}
	
	res, err := r.db.Exec(query, listID, title, description, position, dueDateVal, now, assignedUserID, priority)
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}

	// Insert initial card history log
	_, _ = r.db.Exec("INSERT INTO card_history (card_id, list_id, entered_at) VALUES (?, ?, ?)", id, listID, now)

	return &model.Card{
		ID:             id,
		ListID:         listID,
		Title:          title,
		Description:    description,
		Position:       position,
		DueDate:        dueDate,
		AssignedUserID: assignedUserID,
		Priority:       priority,
		IsArchived:     false,
		CreatedAt:      now,
	}, nil
}

func (r *sqliteBoardRepository) UpdateCard(cardID int64, listID int64, title, description string, position int, dueDate *time.Time, assignedUserID *int64, priority string) (*model.Card, error) {
	if priority == "" {
		priority = "Medium"
	}
	origCard, err := r.GetCardByID(cardID)
	if err == nil && origCard.ListID != listID {
		_ = r.LogCardMovement(cardID, origCard.ListID, listID)
	}

	query := `UPDATE cards SET list_id = ?, title = ?, description = ?, position = ?, due_date = ?, assigned_user_id = ?, priority = ? WHERE id = ?`
	
	var dueDateVal interface{}
	if dueDate != nil {
		dueDateVal = *dueDate
	}
	
	_, err = r.db.Exec(query, listID, title, description, position, dueDateVal, assignedUserID, priority, cardID)
	if err != nil {
		return nil, err
	}

	return r.GetCardByID(cardID)
}

func (r *sqliteBoardRepository) GetCardByID(cardID int64) (*model.Card, error) {
	query := `SELECT id, list_id, title, description, position, due_date, created_at, assigned_user_id, priority, is_archived FROM cards WHERE id = ?`
	row := r.db.QueryRow(query, cardID)

	var c model.Card
	var createdStr string
	var dueStr sql.NullString
	var assignedUserVal sql.NullInt64
	var isArchivedInt int
	err := row.Scan(&c.ID, &c.ListID, &c.Title, &c.Description, &c.Position, &dueStr, &createdStr, &assignedUserVal, &c.Priority, &isArchivedInt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}

	c.IsArchived = isArchivedInt == 1
	c.CreatedAt = parseTime(createdStr)
	if dueStr.Valid && dueStr.String != "" {
		t := parseTime(dueStr.String)
		if !t.IsZero() {
			c.DueDate = &t
		}
	}
	if assignedUserVal.Valid {
		c.AssignedUserID = &assignedUserVal.Int64
	}

	// Fetch labels
	labels, err := r.GetCardLabels(cardID)
	if err == nil {
		c.Labels = labels
	}

	return &c, nil
}

func (r *sqliteBoardRepository) GetCardsByList(listID int64) ([]model.Card, error) {
	query := `SELECT id, list_id, title, description, position, due_date, created_at, assigned_user_id, priority, is_archived FROM cards WHERE list_id = ? AND is_archived = 0 ORDER BY position ASC`
	rows, err := r.db.Query(query, listID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var cards []model.Card
	for rows.Next() {
		var c model.Card
		var createdStr string
		var dueStr sql.NullString
		var assignedUserVal sql.NullInt64
		var isArchivedInt int
		if err := rows.Scan(&c.ID, &c.ListID, &c.Title, &c.Description, &c.Position, &dueStr, &createdStr, &assignedUserVal, &c.Priority, &isArchivedInt); err != nil {
			return nil, err
		}
		c.IsArchived = isArchivedInt == 1
		c.CreatedAt = parseTime(createdStr)
		if dueStr.Valid && dueStr.String != "" {
			t := parseTime(dueStr.String)
			if !t.IsZero() {
				c.DueDate = &t
			}
		}
		if assignedUserVal.Valid {
			c.AssignedUserID = &assignedUserVal.Int64
		}

		// Fetch labels
		labels, err := r.GetCardLabels(c.ID)
		if err == nil {
			c.Labels = labels
		}

		cards = append(cards, c)
	}
	return cards, nil
}

func (r *sqliteBoardRepository) DeleteCard(cardID int64) error {
	query := `DELETE FROM cards WHERE id = ?`
	_, err := r.db.Exec(query, cardID)
	return err
}

func (r *sqliteBoardRepository) ReorderCards(listID int64, cardIDs []int64) error {
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	query := `UPDATE cards SET position = ?, list_id = ? WHERE id = ?`
	for idx, cardID := range cardIDs {
		_, err := tx.Exec(query, idx+1, listID, cardID)
		if err != nil {
			return err
		}
	}

	return tx.Commit()
}

func (r *sqliteBoardRepository) CreateComment(cardID int64, userID int64, userEmail string, text string) (*model.Comment, error) {
	query := `INSERT INTO comments (card_id, user_id, user_email, text, created_at) VALUES (?, ?, ?, ?, ?)`
	now := time.Now()
	res, err := r.db.Exec(query, cardID, userID, userEmail, text, now)
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return &model.Comment{
		ID:        id,
		CardID:    cardID,
		UserID:    userID,
		UserEmail: userEmail,
		Text:      text,
		CreatedAt: now,
	}, nil
}

func (r *sqliteBoardRepository) GetCommentsByCard(cardID int64) ([]model.Comment, error) {
	query := `SELECT id, card_id, user_id, user_email, text, created_at FROM comments WHERE card_id = ? ORDER BY created_at ASC`
	rows, err := r.db.Query(query, cardID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var comments []model.Comment
	for rows.Next() {
		var c model.Comment
		var createdStr string
		if err := rows.Scan(&c.ID, &c.CardID, &c.UserID, &c.UserEmail, &c.Text, &createdStr); err != nil {
			return nil, err
		}
		c.CreatedAt = parseTime(createdStr)
		comments = append(comments, c)
	}
	return comments, nil
}

func (r *sqliteBoardRepository) ArchiveBoard(boardID int64) error {
	query := `UPDATE boards SET is_archived = 1 WHERE id = ?`
	_, err := r.db.Exec(query, boardID)
	return err
}

func (r *sqliteBoardRepository) RestoreBoard(boardID int64) error {
	query := `UPDATE boards SET is_archived = 0 WHERE id = ?`
	_, err := r.db.Exec(query, boardID)
	return err
}

func (r *sqliteBoardRepository) GetArchivedBoards(ownerID int64) ([]model.Board, error) {
	query := `
		SELECT DISTINCT b.id, b.owner_id, b.title, b.is_archived, b.created_at 
		FROM boards b 
		LEFT JOIN board_members bm ON b.id = bm.board_id 
		WHERE (b.owner_id = ? OR bm.user_id = ?) AND b.is_archived = 1
		ORDER BY b.created_at DESC`
	rows, err := r.db.Query(query, ownerID, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var boards []model.Board
	for rows.Next() {
		var b model.Board
		var isArchivedInt int
		var createdAtStr string
		if err := rows.Scan(&b.ID, &b.OwnerID, &b.Title, &isArchivedInt, &createdAtStr); err != nil {
			return nil, err
		}
		b.IsArchived = isArchivedInt == 1
		b.CreatedAt = parseTime(createdAtStr)
		boards = append(boards, b)
	}
	return boards, nil
}

func (r *sqliteBoardRepository) ArchiveCard(cardID int64) error {
	query := `UPDATE cards SET is_archived = 1 WHERE id = ?`
	_, err := r.db.Exec(query, cardID)
	return err
}

func (r *sqliteBoardRepository) RestoreCard(cardID int64) error {
	query := `UPDATE cards SET is_archived = 0 WHERE id = ?`
	_, err := r.db.Exec(query, cardID)
	return err
}

func (r *sqliteBoardRepository) GetArchivedCards(boardID int64) ([]model.Card, error) {
	query := `
		SELECT c.id, c.list_id, c.title, c.description, c.position, c.due_date, c.created_at, c.assigned_user_id, c.priority, c.is_archived 
		FROM cards c 
		JOIN lists l ON c.list_id = l.id 
		WHERE l.board_id = ? AND c.is_archived = 1
		ORDER BY c.created_at DESC`
	rows, err := r.db.Query(query, boardID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var cards []model.Card
	for rows.Next() {
		var c model.Card
		var createdStr string
		var dueStr sql.NullString
		var assignedUserVal sql.NullInt64
		var isArchivedInt int
		if err := rows.Scan(&c.ID, &c.ListID, &c.Title, &c.Description, &c.Position, &dueStr, &createdStr, &assignedUserVal, &c.Priority, &isArchivedInt); err != nil {
			return nil, err
		}
		c.IsArchived = isArchivedInt == 1
		c.CreatedAt = parseTime(createdStr)
		if dueStr.Valid && dueStr.String != "" {
			t := parseTime(dueStr.String)
			if !t.IsZero() {
				c.DueDate = &t
			}
		}
		if assignedUserVal.Valid {
			c.AssignedUserID = &assignedUserVal.Int64
		}
		
		labels, err := r.GetCardLabels(c.ID)
		if err == nil {
			c.Labels = labels
		}
		
		cards = append(cards, c)
	}
	return cards, nil
}

func (r *sqliteBoardRepository) GetAssignedCards(userID int64) ([]model.Card, error) {
	query := `
		SELECT c.id, c.list_id, l.board_id, c.title, c.description, c.position, c.due_date, c.created_at, c.assigned_user_id, c.priority, c.is_archived 
		FROM cards c
		JOIN lists l ON c.list_id = l.id
		WHERE c.assigned_user_id = ? AND c.is_archived = 0 
		ORDER BY c.due_date ASC`
	rows, err := r.db.Query(query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var cards []model.Card
	for rows.Next() {
		var c model.Card
		var createdStr string
		var dueStr sql.NullString
		var assignedUserVal sql.NullInt64
		var isArchivedInt int
		if err := rows.Scan(&c.ID, &c.ListID, &c.BoardID, &c.Title, &c.Description, &c.Position, &dueStr, &createdStr, &assignedUserVal, &c.Priority, &isArchivedInt); err != nil {
			return nil, err
		}
		c.IsArchived = isArchivedInt == 1
		c.CreatedAt = parseTime(createdStr)
		if dueStr.Valid && dueStr.String != "" {
			t := parseTime(dueStr.String)
			if !t.IsZero() {
				c.DueDate = &t
			}
		}
		if assignedUserVal.Valid {
			c.AssignedUserID = &assignedUserVal.Int64
		}
		
		labels, err := r.GetCardLabels(c.ID)
		if err == nil {
			c.Labels = labels
		}
		
		cards = append(cards, c)
	}
	return cards, nil
}

func (r *sqliteBoardRepository) CreateLabel(boardID int64, name, color string) (*model.Label, error) {
	query := `INSERT INTO labels (board_id, name, color) VALUES (?, ?, ?)`
	res, err := r.db.Exec(query, boardID, name, color)
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return &model.Label{
		ID:      id,
		BoardID: boardID,
		Name:    name,
		Color:   color,
	}, nil
}

func (r *sqliteBoardRepository) GetLabels(boardID int64) ([]model.Label, error) {
	query := `SELECT id, board_id, name, color FROM labels WHERE board_id = ?`
	rows, err := r.db.Query(query, boardID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var labels []model.Label
	for rows.Next() {
		var l model.Label
		if err := rows.Scan(&l.ID, &l.BoardID, &l.Name, &l.Color); err != nil {
			return nil, err
		}
		labels = append(labels, l)
	}
	return labels, nil
}

func (r *sqliteBoardRepository) DeleteLabel(labelID int64) error {
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	_, err = tx.Exec(`DELETE FROM card_labels WHERE label_id = ?`, labelID)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`DELETE FROM labels WHERE id = ?`, labelID)
	if err != nil {
		return err
	}

	return tx.Commit()
}

func (r *sqliteBoardRepository) AddLabelToCard(cardID, labelID int64) error {
	query := `INSERT OR IGNORE INTO card_labels (card_id, label_id) VALUES (?, ?)`
	_, err := r.db.Exec(query, cardID, labelID)
	return err
}

func (r *sqliteBoardRepository) RemoveLabelFromCard(cardID, labelID int64) error {
	query := `DELETE FROM card_labels WHERE card_id = ? AND label_id = ?`
	_, err := r.db.Exec(query, cardID, labelID)
	return err
}

func (r *sqliteBoardRepository) GetCardLabels(cardID int64) ([]model.Label, error) {
	query := `
		SELECT l.id, l.board_id, l.name, l.color 
		FROM labels l 
		JOIN card_labels cl ON l.id = cl.label_id 
		WHERE cl.card_id = ?`
	rows, err := r.db.Query(query, cardID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var labels []model.Label
	for rows.Next() {
		var l model.Label
		if err := rows.Scan(&l.ID, &l.BoardID, &l.Name, &l.Color); err != nil {
			return nil, err
		}
		labels = append(labels, l)
	}
	return labels, nil
}

func (r *sqliteBoardRepository) AddBoardMember(boardID, userID int64, role string) error {
	query := `INSERT OR REPLACE INTO board_members (board_id, user_id, role) VALUES (?, ?, ?)`
	_, err := r.db.Exec(query, boardID, userID, role)
	return err
}

func (r *sqliteBoardRepository) RemoveBoardMember(boardID, userID int64) error {
	query := `DELETE FROM board_members WHERE board_id = ? AND user_id = ?`
	_, err := r.db.Exec(query, boardID, userID)
	return err
}

func (r *sqliteBoardRepository) GetBoardMembers(boardID int64) ([]model.BoardMember, error) {
	query := `SELECT board_id, user_id, role FROM board_members WHERE board_id = ?`
	rows, err := r.db.Query(query, boardID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var members []model.BoardMember
	for rows.Next() {
		var m model.BoardMember
		if err := rows.Scan(&m.BoardID, &m.UserID, &m.Role); err != nil {
			return nil, err
		}
		members = append(members, m)
	}
	return members, nil
}

func (r *sqliteBoardRepository) GetBoardMemberRole(boardID, userID int64) (string, error) {
	var ownerID int64
	err := r.db.QueryRow(`SELECT owner_id FROM boards WHERE id = ?`, boardID).Scan(&ownerID)
	if err == nil && ownerID == userID {
		return "owner", nil
	}

	query := `SELECT role FROM board_members WHERE board_id = ? AND user_id = ?`
	var role string
	err = r.db.QueryRow(query, boardID, userID).Scan(&role)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil
		}
		return "", err
	}
	return role, nil
}

func (r *sqliteBoardRepository) Search(userID int64, query string) ([]model.Board, []model.Card, []model.Comment, error) {
	boardQuery := `
		SELECT DISTINCT b.id, b.owner_id, b.title, b.is_archived, b.created_at 
		FROM boards b 
		LEFT JOIN board_members bm ON b.id = bm.board_id 
		WHERE (b.owner_id = ? OR bm.user_id = ?) AND b.is_archived = 0 AND b.title LIKE ?`
	
	likePattern := "%" + query + "%"
	bRows, err := r.db.Query(boardQuery, userID, userID, likePattern)
	var boards []model.Board
	if err == nil {
		defer bRows.Close()
		for bRows.Next() {
			var b model.Board
			var isArchivedInt int
			var createdAtStr string
			if err := bRows.Scan(&b.ID, &b.OwnerID, &b.Title, &isArchivedInt, &createdAtStr); err == nil {
				b.IsArchived = isArchivedInt == 1
				b.CreatedAt = parseTime(createdAtStr)
				boards = append(boards, b)
			}
		}
	}

	cardQuery := `
		SELECT DISTINCT c.id, c.list_id, l.board_id, c.title, c.description, c.position, c.due_date, c.created_at, c.assigned_user_id, c.priority, c.is_archived 
		FROM cards c 
		JOIN lists l ON c.list_id = l.id
		JOIN boards b ON l.board_id = b.id
		LEFT JOIN board_members bm ON b.id = bm.board_id
		WHERE (b.owner_id = ? OR bm.user_id = ?) AND c.is_archived = 0 AND (c.title LIKE ? OR c.description LIKE ?)`
	
	cRows, err := r.db.Query(cardQuery, userID, userID, likePattern, likePattern)
	var cards []model.Card
	if err == nil {
		defer cRows.Close()
		for cRows.Next() {
			var c model.Card
			var createdStr string
			var dueStr sql.NullString
			var assignedUserVal sql.NullInt64
			var isArchivedInt int
			if err := cRows.Scan(&c.ID, &c.ListID, &c.BoardID, &c.Title, &c.Description, &c.Position, &dueStr, &createdStr, &assignedUserVal, &c.Priority, &isArchivedInt); err == nil {
				c.IsArchived = isArchivedInt == 1
				c.CreatedAt = parseTime(createdStr)
				if dueStr.Valid && dueStr.String != "" {
					t := parseTime(dueStr.String)
					if !t.IsZero() {
						c.DueDate = &t
					}
				}
				if assignedUserVal.Valid {
					c.AssignedUserID = &assignedUserVal.Int64
				}
				
				labels, _ := r.GetCardLabels(c.ID)
				c.Labels = labels
				cards = append(cards, c)
			}
		}
	}

	commentQuery := `
		SELECT DISTINCT co.id, co.card_id, l.board_id, co.user_id, co.user_email, co.text, co.created_at 
		FROM comments co
		JOIN cards c ON co.card_id = c.id
		JOIN lists l ON c.list_id = l.id
		JOIN boards b ON l.board_id = b.id
		LEFT JOIN board_members bm ON b.id = bm.board_id
		WHERE (b.owner_id = ? OR bm.user_id = ?) AND co.text LIKE ?`
	
	coRows, err := r.db.Query(commentQuery, userID, userID, likePattern)
	var comments []model.Comment
	if err == nil {
		defer coRows.Close()
		for coRows.Next() {
			var co model.Comment
			var createdStr string
			if err := coRows.Scan(&co.ID, &co.CardID, &co.BoardID, &co.UserID, &co.UserEmail, &co.Text, &createdStr); err == nil {
				co.CreatedAt = parseTime(createdStr)
				comments = append(comments, co)
			}
		}
	}

	return boards, cards, comments, nil
}

func (r *sqliteBoardRepository) LogCardMovement(cardID int64, fromListID, toListID int64) error {
	now := time.Now()
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	_, err = tx.Exec(`UPDATE card_history SET left_at = ? WHERE card_id = ? AND list_id = ? AND left_at IS NULL`, now, cardID, fromListID)
	if err != nil {
		return err
	}

	_, err = tx.Exec(`INSERT INTO card_history (card_id, list_id, entered_at) VALUES (?, ?, ?)`, cardID, toListID, now)
	if err != nil {
		return err
	}

	return tx.Commit()
}

func (r *sqliteBoardRepository) GetCardHistory(boardID int64) ([]model.CardHistory, error) {
	query := `
		SELECT ch.id, ch.card_id, ch.list_id, l.title, ch.entered_at, ch.left_at 
		FROM card_history ch
		JOIN lists l ON ch.list_id = l.id
		WHERE l.board_id = ?
		ORDER BY ch.entered_at ASC`
	rows, err := r.db.Query(query, boardID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var history []model.CardHistory
	for rows.Next() {
		var h model.CardHistory
		var enteredStr string
		var leftStr sql.NullString
		if err := rows.Scan(&h.ID, &h.CardID, &h.ListID, &h.ListTitle, &enteredStr, &leftStr); err != nil {
			return nil, err
		}
		h.EnteredAt = parseTime(enteredStr)
		if leftStr.Valid && leftStr.String != "" {
			t := parseTime(leftStr.String)
			h.LeftAt = &t
		}
		history = append(history, h)
	}
	return history, nil
}

func (r *sqliteBoardRepository) GetBoardIDByCardID(cardID int64) (int64, error) {
	var boardID int64
	query := `SELECT l.board_id FROM lists l JOIN cards c ON c.list_id = l.id WHERE c.id = ?`
	err := r.db.QueryRow(query, cardID).Scan(&boardID)
	return boardID, err
}

func (r *sqliteBoardRepository) GetBoardIDByLabelID(labelID int64) (int64, error) {
	var boardID int64
	query := `SELECT board_id FROM labels WHERE id = ?`
	err := r.db.QueryRow(query, labelID).Scan(&boardID)
	return boardID, err
}
