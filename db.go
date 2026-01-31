package main

// Database layer for the watchlist application.
// Uses SQLite for storage with sqlx for query building.

import (
	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"
)

var db *sqlx.DB

func initDB(path string) error {
	var err error
	db, err = sqlx.Connect("sqlite3", path)
	if err != nil {
		return err
	}

	schema := `
	CREATE TABLE IF NOT EXISTS users (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL UNIQUE,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);

	CREATE TABLE IF NOT EXISTS items (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		title TEXT NOT NULL,
		item_type TEXT NOT NULL,
		tmdb_id TEXT DEFAULT '',
		poster TEXT DEFAULT '',
		genre TEXT DEFAULT '',
		imdb_rating TEXT DEFAULT '',
		rotten_tomatoes TEXT DEFAULT '',
		metacritic TEXT DEFAULT '',
		trailer_url TEXT DEFAULT '',
		notes TEXT DEFAULT '',
		watched BOOLEAN DEFAULT FALSE,
		rating INTEGER CHECK(rating >= 1 AND rating <= 10),
		review TEXT DEFAULT '',
		user_id INTEGER REFERENCES users(id),
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);
	CREATE INDEX IF NOT EXISTS idx_items_watched ON items(watched);
	CREATE INDEX IF NOT EXISTS idx_items_tmdb_id ON items(tmdb_id);
	CREATE INDEX IF NOT EXISTS idx_items_user_id ON items(user_id);
	`
	if _, err = db.Exec(schema); err != nil {
		return err
	}

	// Add user_id column if it doesn't exist (migration for existing databases)
	db.Exec(`ALTER TABLE items ADD COLUMN user_id INTEGER REFERENCES users(id)`)

	// Create default user if not exists
	db.Exec(`INSERT OR IGNORE INTO users (id, name) VALUES (1, 'Default')`)

	// Migrate existing items to default user
	db.Exec(`UPDATE items SET user_id = 1 WHERE user_id IS NULL`)

	return nil
}

// Users

func getAllUsers() ([]User, error) {
	var users []User
	err := db.Select(&users, `SELECT * FROM users ORDER BY id`)
	return users, err
}

func getUser(id int64) (*User, error) {
	var user User
	err := db.Get(&user, `SELECT * FROM users WHERE id = ?`, id)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func createUser(name string) (int64, error) {
	result, err := db.Exec(`INSERT INTO users (name) VALUES (?)`, name)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

// Items

func getAllItems(userID int64) ([]Item, error) {
	var items []Item
	err := db.Select(&items, `SELECT * FROM items WHERE user_id = ? ORDER BY created_at DESC`, userID)
	return items, err
}

func getUnwatchedItems(userID int64) ([]Item, error) {
	var items []Item
	err := db.Select(&items, `SELECT * FROM items WHERE user_id = ? AND watched = FALSE ORDER BY created_at DESC`, userID)
	return items, err
}

func getWatchedItems(userID int64) ([]Item, error) {
	var items []Item
	err := db.Select(&items, `SELECT * FROM items WHERE user_id = ? AND watched = TRUE ORDER BY created_at DESC`, userID)
	return items, err
}

func getLovedItems(userID int64) ([]Item, error) {
	var items []Item
	err := db.Select(&items, `SELECT * FROM items WHERE user_id = ? AND rating >= 8 ORDER BY created_at DESC`, userID)
	return items, err
}

func getItem(id int64) (*Item, error) {
	var item Item
	err := db.Get(&item, `SELECT * FROM items WHERE id = ?`, id)
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func createItem(title, itemType, tmdbID, poster, genre, imdbRating, rottenTomatoes, metacritic, trailerURL string, userID int64) (int64, error) {
	result, err := db.Exec(`
		INSERT INTO items (title, item_type, tmdb_id, poster, genre, imdb_rating, rotten_tomatoes, metacritic, trailer_url, user_id)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, title, itemType, tmdbID, poster, genre, imdbRating, rottenTomatoes, metacritic, trailerURL, userID)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

func toggleWatched(id int64) error {
	_, err := db.Exec(`UPDATE items SET watched = NOT watched WHERE id = ?`, id)
	return err
}

func updateRating(id int64, rating int, review string) error {
	_, err := db.Exec(`UPDATE items SET rating = ?, review = ? WHERE id = ?`, rating, review, id)
	return err
}

func deleteItem(id int64) error {
	_, err := db.Exec(`DELETE FROM items WHERE id = ?`, id)
	return err
}
