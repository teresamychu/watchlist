package main

// HTTP handlers for the watchlist web application.
// Includes page rendering, user management, item CRUD, and search functionality.

import (
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
)

// Reusable HTTP client with connection pooling
var httpClient = &http.Client{
	Timeout: 10 * time.Second,
	Transport: &http.Transport{
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 20,
	},
}

var templates *template.Template

const userCookieName = "watchlist_user_id"

func getCurrentUser(r *http.Request) int64 {
	cookie, err := r.Cookie(userCookieName)
	if err != nil {
		return 1 // Default user
	}
	userID, err := strconv.ParseInt(cookie.Value, 10, 64)
	if err != nil {
		return 1
	}
	return userID
}

func setCurrentUser(w http.ResponseWriter, userID int64) {
	http.SetCookie(w, &http.Cookie{
		Name:     userCookieName,
		Value:    strconv.FormatInt(userID, 10),
		Path:     "/",
		MaxAge:   365 * 24 * 60 * 60, // 1 year
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

// splitByType separates items into movies and shows
func splitByType(items []Item) (movies, shows []Item) {
	for _, item := range items {
		if item.ItemType == "show" {
			shows = append(shows, item)
		} else {
			movies = append(movies, item)
		}
	}
	return
}

func render(w http.ResponseWriter, name string, data any) {
	templates.ExecuteTemplate(w, name, data)
}

func loadTemplates() error {
	funcMap := template.FuncMap{
		"deref": func(i *int) int {
			if i == nil {
				return 0
			}
			return *i
		},
		"seq": func(start, end int) []int {
			var result []int
			for i := start; i <= end; i++ {
				result = append(result, i)
			}
			return result
		},
	}

	var err error
	templates, err = template.New("").Funcs(funcMap).ParseGlob("templates/*.html")
	return err
}

// User handlers

func handleListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := getAllUsers()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	currentUserID := getCurrentUser(r)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"users":         users,
		"currentUserId": currentUserID,
	})
}

func handleCreateUser(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.FormValue("name"))
	if name == "" {
		http.Error(w, "Name is required", http.StatusBadRequest)
		return
	}

	id, err := createUser(name)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint") {
			http.Error(w, "User already exists", http.StatusConflict)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Switch to the new user
	setCurrentUser(w, id)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"id":   id,
		"name": name,
	})
}

func handleSwitchUser(w http.ResponseWriter, r *http.Request) {
	userID, err := strconv.ParseInt(r.FormValue("userId"), 10, 64)
	if err != nil {
		http.Error(w, "Invalid user ID", http.StatusBadRequest)
		return
	}

	// Verify user exists
	user, err := getUser(userID)
	if err != nil {
		http.Error(w, "User not found", http.StatusNotFound)
		return
	}

	setCurrentUser(w, userID)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"id":   user.ID,
		"name": user.Name,
	})
}

// Page handlers

func handleIndex(w http.ResponseWriter, r *http.Request) {
	userID := getCurrentUser(r)
	items, err := getUnwatchedItems(userID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	movies, shows := splitByType(items)

	users, _ := getAllUsers()
	currentUser, _ := getUser(userID)

	data := map[string]any{
		"Movies":      movies,
		"Shows":       shows,
		"Page":        "watchlist",
		"Users":       users,
		"CurrentUser": currentUser,
	}
	render(w, "index.html", data)
}

func handleWatched(w http.ResponseWriter, r *http.Request) {
	userID := getCurrentUser(r)
	items, err := getWatchedItems(userID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	movies, shows := splitByType(items)

	users, _ := getAllUsers()
	currentUser, _ := getUser(userID)

	data := map[string]any{
		"Movies":      movies,
		"Shows":       shows,
		"Page":        "watched",
		"Users":       users,
		"CurrentUser": currentUser,
	}
	render(w, "watched.html", data)
}

// Item handlers

func handleAddItem(w http.ResponseWriter, r *http.Request) {
	userID := getCurrentUser(r)
	title := r.FormValue("title")
	itemType := r.FormValue("type")
	tmdbID := r.FormValue("tmdbId")
	poster := r.FormValue("poster")
	year := r.FormValue("year")

	if title == "" {
		http.Error(w, "Title is required", http.StatusBadRequest)
		return
	}
	if itemType == "" {
		itemType = "movie"
	}

	// Fetch OMDB and trailer data in parallel
	var genre, imdbRating, rottenTomatoes, metacritic, trailerURL string
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		genre, imdbRating, rottenTomatoes, metacritic = fetchOMDBData(title, year)
	}()
	go func() {
		defer wg.Done()
		trailerURL = fetchTrailerURL(tmdbID, itemType)
	}()
	wg.Wait()

	_, err := createItem(title, itemType, tmdbID, poster, genre, imdbRating, rottenTomatoes, metacritic, trailerURL, userID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Return updated list for HTMX
	items, _ := getUnwatchedItems(userID)
	movies, shows := splitByType(items)
	render(w, "item-sections", map[string]any{"Movies": movies, "Shows": shows})
}

func handleAddWatchedItem(w http.ResponseWriter, r *http.Request) {
	userID := getCurrentUser(r)
	title := r.FormValue("title")
	itemType := r.FormValue("type")
	tmdbID := r.FormValue("tmdbId")
	poster := r.FormValue("poster")
	year := r.FormValue("year")

	if title == "" {
		http.Error(w, "Title is required", http.StatusBadRequest)
		return
	}
	if itemType == "" {
		itemType = "movie"
	}

	// Fetch OMDB and trailer data in parallel
	var genre, imdbRating, rottenTomatoes, metacritic, trailerURL string
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		genre, imdbRating, rottenTomatoes, metacritic = fetchOMDBData(title, year)
	}()
	go func() {
		defer wg.Done()
		trailerURL = fetchTrailerURL(tmdbID, itemType)
	}()
	wg.Wait()

	id, err := createItem(title, itemType, tmdbID, poster, genre, imdbRating, rottenTomatoes, metacritic, trailerURL, userID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Mark as watched immediately
	toggleWatched(id)

	// Return updated watched list
	items, _ := getWatchedItems(userID)
	movies, shows := splitByType(items)
	render(w, "watched-sections", map[string]any{"Movies": movies, "Shows": shows})
}

func handleToggleWatched(w http.ResponseWriter, r *http.Request) {
	userID := getCurrentUser(r)
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)

	err := toggleWatched(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Check which page the request came from
	referer := r.Header.Get("Referer")
	if strings.Contains(referer, "/watched") {
		items, _ := getWatchedItems(userID)
		movies, shows := splitByType(items)
		render(w, "watched-sections", map[string]any{"Movies": movies, "Shows": shows})
	} else {
		items, _ := getUnwatchedItems(userID)
		movies, shows := splitByType(items)
		render(w, "item-sections", map[string]any{"Movies": movies, "Shows": shows})
	}
}

func handleUpdateRating(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	rating, _ := strconv.Atoi(r.FormValue("rating"))
	review := r.FormValue("review")

	err := updateRating(id, rating, review)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	item, _ := getItem(id)
	render(w, "watched-item", item)
}

func handleDeleteItem(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)

	err := deleteItem(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
}

// Suggestions handlers

func handleSuggestionsItems(w http.ResponseWriter, r *http.Request) {
	userID := getCurrentUser(r)

	// Get user IDs to include (current user + watching with)
	watchingWith := r.URL.Query()["with"]

	// Collect watched items and track user counts
	userCounts := make(map[string]int)
	itemByKey := make(map[string]Item)

	// Add current user's items
	items, _ := getWatchedItems(userID)
	for _, item := range items {
		key := item.TmdbID
		if key == "" {
			key = fmt.Sprintf("notmdb-%d", item.ID)
		}
		userCounts[key]++
		itemByKey[key] = item
	}

	// Add selected users' items
	for _, idStr := range watchingWith {
		if id, err := strconv.ParseInt(idStr, 10, 64); err == nil && id != userID {
			items, _ := getWatchedItems(id)
			for _, item := range items {
				key := item.TmdbID
				if key == "" {
					key = fmt.Sprintf("notmdb-%d", item.ID)
				}
				userCounts[key]++
				if _, exists := itemByKey[key]; !exists {
					itemByKey[key] = item
				}
			}
		}
	}

	// Build response
	var movies, shows []map[string]any
	for key, item := range itemByKey {
		entry := map[string]any{
			"tmdbId":    item.TmdbID,
			"title":     item.Title,
			"poster":    item.Poster,
			"userCount": userCounts[key],
		}
		if item.ItemType == "show" {
			shows = append(shows, entry)
		} else {
			movies = append(movies, entry)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"movies": movies,
		"shows":  shows,
	})
}

func handleSuggestions(w http.ResponseWriter, r *http.Request) {
	userID := getCurrentUser(r)
	users, _ := getAllUsers()
	currentUser, _ := getUser(userID)

	// Other users (excluding current user) for the "watching with" selector
	var otherUsers []User
	for _, u := range users {
		if u.ID != userID {
			otherUsers = append(otherUsers, u)
		}
	}

	// Check if watching with others via query params
	selectedUserIDs := r.URL.Query()["with"]
	var selectedUsers []User
	for _, idStr := range selectedUserIDs {
		if id, err := strconv.ParseInt(idStr, 10, 64); err == nil {
			if id != userID { // Don't add current user twice
				if user, err := getUser(id); err == nil {
					selectedUsers = append(selectedUsers, *user)
				}
			}
		}
	}

	// Collect watched items and track how many users watched each (for shared taste scoring)
	// Key: tmdbID, Value: count of users who watched it
	userCounts := make(map[string]int)
	itemByKey := make(map[string]Item)

	// Count current user's items
	items, _ := getWatchedItems(userID)
	for _, item := range items {
		key := item.TmdbID
		if key == "" {
			key = fmt.Sprintf("notmdb-%d", item.ID)
		}
		userCounts[key]++
		itemByKey[key] = item
	}

	// Count selected users' items
	for _, user := range selectedUsers {
		items, _ := getWatchedItems(user.ID)
		for _, item := range items {
			key := item.TmdbID
			if key == "" {
				key = fmt.Sprintf("notmdb-%d", item.ID)
			}
			userCounts[key]++
			if _, exists := itemByKey[key]; !exists {
				itemByKey[key] = item
			}
		}
	}

	// Build final lists
	var watchedMovies, watchedShows []Item
	for _, item := range itemByKey {
		if item.ItemType == "show" {
			watchedShows = append(watchedShows, item)
		} else {
			watchedMovies = append(watchedMovies, item)
		}
	}

	// Build list of selected user IDs for the template (as int64 for JS)
	var watchingWithIDs []int64
	for _, u := range selectedUsers {
		watchingWithIDs = append(watchingWithIDs, u.ID)
	}

	data := map[string]any{
		"LovedMovies":     watchedMovies,
		"LovedShows":      watchedShows,
		"Page":            "suggestions",
		"Users":           users,
		"OtherUsers":      otherUsers,
		"CurrentUser":     currentUser,
		"SelectedUsers":   selectedUsers,
		"SelectedUserIDs": watchingWithIDs,
		"UserCounts":      userCounts, // map[tmdbID]count for shared taste scoring
	}
	render(w, "suggestions.html", data)
}

// Search handler (TMDB proxy)

type TMDBSearchResult struct {
	Results []struct {
		ID           int    `json:"id"`
		Title        string `json:"title"`          // for movies
		Name         string `json:"name"`           // for TV shows
		ReleaseDate  string `json:"release_date"`   // for movies
		FirstAirDate string `json:"first_air_date"` // for TV shows
		MediaType    string `json:"media_type"`
		Overview     string `json:"overview"`
		PosterPath   string `json:"poster_path"`
	} `json:"results"`
}

type SearchResult struct {
	TmdbID   int    `json:"tmdbId"`
	Title    string `json:"title"`
	Year     string `json:"year"`
	Type     string `json:"type"`
	Poster   string `json:"poster"`
	Overview string `json:"overview"`
}

type OMDBResponse struct {
	Title      string `json:"Title"`
	Year       string `json:"Year"`
	Rated      string `json:"Rated"`
	Genre      string `json:"Genre"`
	ImdbRating string `json:"imdbRating"`
	Ratings    []struct {
		Source string `json:"Source"`
		Value  string `json:"Value"`
	} `json:"Ratings"`
	Response string `json:"Response"`
}

func fetchOMDBData(title, year string) (genre, imdb, rt, meta string) {
	if omdbAPIKey == "" {
		return "", "", "", ""
	}

	omdbURL := fmt.Sprintf("http://www.omdbapi.com/?t=%s&y=%s&apikey=%s",
		url.QueryEscape(title), year, omdbAPIKey)

	resp, err := httpClient.Get(omdbURL)
	if err != nil {
		return "", "", "", ""
	}
	defer resp.Body.Close()

	var omdb OMDBResponse
	if err := json.NewDecoder(resp.Body).Decode(&omdb); err != nil {
		return "", "", "", ""
	}

	if omdb.Response != "True" {
		return "", "", "", ""
	}

	genre = omdb.Genre
	imdb = omdb.ImdbRating
	for _, r := range omdb.Ratings {
		switch r.Source {
		case "Rotten Tomatoes":
			rt = r.Value
		case "Metacritic":
			meta = r.Value
		}
	}
	return genre, imdb, rt, meta
}

func fetchTrailerURL(tmdbID, itemType string) string {
	if tmdbAPIKey == "" || tmdbID == "" {
		return ""
	}

	// Use movie or tv endpoint based on type
	mediaType := "movie"
	if itemType == "show" {
		mediaType = "tv"
	}

	tmdbURL := fmt.Sprintf("https://api.themoviedb.org/3/%s/%s/videos?api_key=%s",
		mediaType, tmdbID, tmdbAPIKey)

	resp, err := httpClient.Get(tmdbURL)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()

	var result struct {
		Results []struct {
			Key  string `json:"key"`
			Site string `json:"site"`
			Type string `json:"type"`
		} `json:"results"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return ""
	}

	// Look for a YouTube trailer
	for _, v := range result.Results {
		if v.Site == "YouTube" && v.Type == "Trailer" {
			return "https://www.youtube.com/watch?v=" + v.Key
		}
	}

	return ""
}

func handleSearch(w http.ResponseWriter, r *http.Request) {
	if tmdbAPIKey == "" {
		http.Error(w, "TMDB API key not configured", http.StatusServiceUnavailable)
		return
	}

	query := r.URL.Query().Get("q")
	if query == "" {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte("[]"))
		return
	}

	// Search TMDB multi endpoint (movies + TV)
	tmdbURL := fmt.Sprintf(
		"https://api.themoviedb.org/3/search/multi?api_key=%s&query=%s&include_adult=false",
		tmdbAPIKey,
		url.QueryEscape(query),
	)

	resp, err := httpClient.Get(tmdbURL)
	if err != nil {
		http.Error(w, "Failed to search TMDB", http.StatusInternalServerError)
		return
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		http.Error(w, "Failed to read response", http.StatusInternalServerError)
		return
	}

	var tmdbResults TMDBSearchResult
	if err := json.Unmarshal(body, &tmdbResults); err != nil {
		http.Error(w, "Failed to parse response", http.StatusInternalServerError)
		return
	}

	// Transform to simpler format
	results := make([]SearchResult, 0)
	for _, r := range tmdbResults.Results {
		// Skip person results
		if r.MediaType == "person" {
			continue
		}

		result := SearchResult{TmdbID: r.ID}

		if r.MediaType == "movie" {
			result.Title = r.Title
			result.Type = "movie"
			if len(r.ReleaseDate) >= 4 {
				result.Year = r.ReleaseDate[:4]
			}
		} else if r.MediaType == "tv" {
			result.Title = r.Name
			result.Type = "show"
			if len(r.FirstAirDate) >= 4 {
				result.Year = r.FirstAirDate[:4]
			}
		}

		if r.PosterPath != "" {
			result.Poster = "https://image.tmdb.org/t/p/w92" + r.PosterPath
		}
		result.Overview = r.Overview

		if result.Title != "" {
			results = append(results, result)
		}

		// Limit to 10 results
		if len(results) >= 10 {
			break
		}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(results)
}
