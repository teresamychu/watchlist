# Watchlist

A personal movie and TV show tracking app with smart recommendations.

## Features

- Track movies and TV shows you want to watch
- Mark items as watched and rate them
- Multi-user support (cookie-based, no auth)
- Smart recommendations based on your watch history
- "Watching with" mode for group recommendations
- Autocomplete search powered by TMDB

## Tech Stack

- **Backend:** Go with Chi router
- **Database:** SQLite
- **Frontend:** HTML templates, Tailwind CSS, DaisyUI
- **APIs:** TMDB (search, recommendations), OMDB (ratings)

## Running Locally

1. Clone the repo
2. Copy `.env.example` to `.env` and add your API keys:
   - [TMDB API key](https://www.themoviedb.org/settings/api)
   - [OMDB API key](https://www.omdbapi.com/apikey.aspx)
3. Run the server:
   ```bash
   go run .
   ```
4. Open http://localhost:8080

## Recommendation Algorithm

The recommendation engine uses multiple signals:
- Similar titles from TMDB
- TMDB's recommendation API
- Keyword matching across your watched items
- Shared taste scoring (items watched by multiple users get weighted higher)

Results are categorized into: Popular, Newest, Hidden Gems, and Classics.
