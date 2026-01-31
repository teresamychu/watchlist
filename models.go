package main

import "time"

// User represents a user account in the system.
// Users are identified by a simple cookie - no authentication required.
type User struct {
	ID        int64     `db:"id"`
	Name      string    `db:"name"`
	CreatedAt time.Time `db:"created_at"`
}

// Item represents a movie or TV show in a user's watchlist.
type Item struct {
	ID             int64     `db:"id"`
	Title          string    `db:"title"`
	ItemType       string    `db:"item_type"` // "movie" or "show"
	TmdbID         string    `db:"tmdb_id"`
	Poster         string    `db:"poster"`
	Genre          string    `db:"genre"`
	ImdbRating     string    `db:"imdb_rating"`
	RottenTomatoes string    `db:"rotten_tomatoes"`
	Metacritic     string    `db:"metacritic"`
	TrailerURL     string    `db:"trailer_url"`
	Notes          string    `db:"notes"`
	Watched        bool      `db:"watched"`
	Rating         *int      `db:"rating"`
	Review         string    `db:"review"`
	UserID         int64     `db:"user_id"`
	CreatedAt      time.Time `db:"created_at"`
}
