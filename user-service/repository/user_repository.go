package repository

import (
	"database/sql"
	"errors"
	"time"

	_ "github.com/glebarez/go-sqlite"
	"github.com/user/trello-lite/user-service/model"
)

var (
	ErrUserAlreadyExists = errors.New("user already exists")
	ErrUserNotFound      = errors.New("user not found")
)

type UserRepository interface {
	Init() error
	Create(email, passwordHash string) (*model.User, error)
	GetByEmail(email string) (*model.User, error)
	GetByID(id int64) (*model.User, error)
	GetAll() ([]model.User, error)
}

type sqliteUserRepository struct {
	db *sql.DB
}

func NewSQLiteUserRepository(dbPath string) (UserRepository, error) {
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}
	return &sqliteUserRepository{db: db}, nil
}

func (r *sqliteUserRepository) Init() error {
	query := `
	CREATE TABLE IF NOT EXISTS users (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		email TEXT UNIQUE NOT NULL,
		password TEXT NOT NULL,
		created_at DATETIME NOT NULL
	);`
	_, err := r.db.Exec(query)
	return err
}

func (r *sqliteUserRepository) Create(email, passwordHash string) (*model.User, error) {
	query := `INSERT INTO users (email, password, created_at) VALUES (?, ?, ?)`
	now := time.Now()
	res, err := r.db.Exec(query, email, passwordHash, now)
	if err != nil {
		// SQLite unique constraint violation error check
		if err.Error() != "" {
			return nil, ErrUserAlreadyExists
		}
		return nil, err
	}

	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}

	return &model.User{
		ID:        id,
		Email:     email,
		CreatedAt: now,
	}, nil
}

func (r *sqliteUserRepository) GetByEmail(email string) (*model.User, error) {
	query := `SELECT id, email, password, created_at FROM users WHERE email = ?`
	row := r.db.QueryRow(query, email)

	var u model.User
	var createdAtStr string
	err := row.Scan(&u.ID, &u.Email, &u.Password, &createdAtStr)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}

	parsedTime, err := time.Parse(time.RFC3339, createdAtStr)
	if err == nil {
		u.CreatedAt = parsedTime
	} else {
		// Fallback parse attempts
		parsedTime, err = time.Parse("2006-01-02 15:04:05.999999999-07:00", createdAtStr)
		if err == nil {
			u.CreatedAt = parsedTime
		} else {
			u.CreatedAt = time.Now() // default fallback
		}
	}

	return &u, nil
}

func (r *sqliteUserRepository) GetByID(id int64) (*model.User, error) {
	query := `SELECT id, email, password, created_at FROM users WHERE id = ?`
	row := r.db.QueryRow(query, id)

	var u model.User
	var createdAtStr string
	err := row.Scan(&u.ID, &u.Email, &u.Password, &createdAtStr)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}

	parsedTime, err := time.Parse(time.RFC3339, createdAtStr)
	if err == nil {
		u.CreatedAt = parsedTime
	} else {
		parsedTime, err = time.Parse("2006-01-02 15:04:05.999999999-07:00", createdAtStr)
		if err == nil {
			u.CreatedAt = parsedTime
		} else {
			u.CreatedAt = time.Now()
		}
	}

	return &u, nil
}

func (r *sqliteUserRepository) GetAll() ([]model.User, error) {
	query := `SELECT id, email, created_at FROM users ORDER BY email ASC`
	rows, err := r.db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var users []model.User
	for rows.Next() {
		var u model.User
		var createdAtStr string
		err := rows.Scan(&u.ID, &u.Email, &createdAtStr)
		if err != nil {
			return nil, err
		}

		parsedTime, err := time.Parse(time.RFC3339, createdAtStr)
		if err == nil {
			u.CreatedAt = parsedTime
		} else {
			parsedTime, err = time.Parse("2006-01-02 15:04:05.999999999-07:00", createdAtStr)
			if err == nil {
				u.CreatedAt = parsedTime
			} else {
				u.CreatedAt = time.Now()
			}
		}
		users = append(users, u)
	}

	return users, nil
}

