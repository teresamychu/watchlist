// Watchlist is a personal movie and TV show tracking application.
// It provides a web interface for managing your watchlist, tracking what you've seen,
// and getting smart recommendations based on your viewing history.
package main

import (
	"fmt"
	"log"
	"net/http"
	"os"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/joho/godotenv"
)

var tmdbAPIKey string
var omdbAPIKey string

func main() {
	godotenv.Load() // Load .env file if present

	tmdbAPIKey = os.Getenv("TMDB_API_KEY")
	if tmdbAPIKey == "" {
		log.Println("Warning: TMDB_API_KEY not set - autocomplete disabled")
	}
	omdbAPIKey = os.Getenv("OMDB_API_KEY")
	if omdbAPIKey == "" {
		log.Println("Warning: OMDB_API_KEY not set - ratings disabled")
	}
	// Initialize database
	if err := initDB("watchlist.db"); err != nil {
		log.Fatal("Failed to initialize database:", err)
	}

	// Load templates
	if err := loadTemplates(); err != nil {
		log.Fatal("Failed to load templates:", err)
	}

	// Setup router
	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	// Static files
	r.Handle("/static/*", http.StripPrefix("/static/", http.FileServer(http.Dir("static"))))

	// Pages
	r.Get("/", handleIndex)
	r.Get("/watched", handleWatched)
	r.Get("/suggestions", handleSuggestions)
	r.Get("/api/suggestions/items", handleSuggestionsItems)

	// User API
	r.Get("/users", handleListUsers)
	r.Post("/users", handleCreateUser)
	r.Post("/users/switch", handleSwitchUser)

	// Recommendations API
	r.Post("/api/recommendations", handleGetRecommendations)

	// Item API
	r.Post("/items", handleAddItem)
	r.Post("/items/watched", handleAddWatchedItem)
	r.Post("/items/{id}/toggle", handleToggleWatched)
	r.Post("/items/{id}/rate", handleUpdateRating)
	r.Delete("/items/{id}", handleDeleteItem)

	// Search API (TMDB proxy)
	r.Get("/api/search", handleSearch)

	fmt.Println("Server running at http://localhost:8080")
	log.Fatal(http.ListenAndServe(":8080", r))
}
