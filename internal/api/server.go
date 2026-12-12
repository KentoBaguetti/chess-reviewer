package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"chesslab/internal/game"
	"chesslab/internal/jobs"
	"chesslab/internal/storage/sqlite"
)

const Prefix = "/api/v1"

type Server struct {
	Mux    *http.ServeMux
	store  *sqlite.Store
	jobs   *jobs.Manager
	config Config
}

type Config struct {
	Version         string
	EngineAvailable bool
	DefaultTimezone string
}

func New(store *sqlite.Store, manager *jobs.Manager, config Config) *Server {
	if config.DefaultTimezone == "" {
		config.DefaultTimezone = "Local"
	}
	server := &Server{
		Mux: http.NewServeMux(), store: store, jobs: manager, config: config,
	}
	server.Mux.HandleFunc("GET "+Prefix+"/status", server.status)
	server.Mux.HandleFunc("GET "+Prefix+"/legal-moves", legalMoves)
	server.Mux.HandleFunc("GET "+Prefix+"/openings/progress", server.openingProgress)
	server.Mux.HandleFunc("POST "+Prefix+"/openings/progress", server.openingProgress)
	server.Mux.HandleFunc("PATCH "+Prefix+"/settings", server.updateSettings)
	server.Mux.HandleFunc("POST "+Prefix+"/imports/pgn", server.importPGN)
	server.Mux.HandleFunc("GET "+Prefix+"/games", server.listGames)
	server.Mux.HandleFunc("GET "+Prefix+"/games/{id}", server.getGame)
	server.Mux.HandleFunc("PATCH "+Prefix+"/games/{id}", server.updatePlayerColor)
	server.Mux.HandleFunc("GET "+Prefix+"/jobs", server.listJobs)
	server.Mux.HandleFunc("GET "+Prefix+"/jobs/{id}", server.getJob)
	server.Mux.HandleFunc("POST "+Prefix+"/jobs/{id}/cancel", server.cancelJob)
	server.Mux.HandleFunc(Prefix+"/", func(w http.ResponseWriter, r *http.Request) {
		WriteError(w, http.StatusNotFound, "not_found", "This API route is unavailable.", false)
	})
	return server
}

// Return every legal move without evaluating or ranking candidates.
func legalMoves(w http.ResponseWriter, r *http.Request) {
	fen := r.URL.Query().Get("fen")
	if len(fen) > 256 {
		WriteError(w, http.StatusBadRequest, "invalid_fen", "Invalid board position.", false)
		return
	}
	position, err := game.ParseFEN(fen)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_fen", "Invalid board position.", false)
		return
	}
	WriteJSON(w, http.StatusOK, position.LegalMoves())
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.ServeChecked(w, r, s.Mux)
}

// ServeChecked applies host and origin checks before any workflow middleware.
func (s *Server) ServeChecked(w http.ResponseWriter, r *http.Request, next http.Handler) {
	if !IsLoopbackHost(r.Host) {
		WriteError(w, http.StatusForbidden, "forbidden_host", "Open Chess Lab using its local address.", false)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead && !matchingOrigin(r) {
		WriteError(w, http.StatusForbidden, "forbidden_origin", "Open Chess Lab from the same local origin.", false)
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if strings.HasPrefix(r.URL.Path, Prefix+"/") {
		w.Header().Set("Cache-Control", "no-store")
	}
	next.ServeHTTP(w, r)
}

func IsLoopbackHost(hostPort string) bool {
	host := hostPort
	if parsed, _, err := net.SplitHostPort(hostPort); err == nil {
		host = parsed
	}
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	return net.ParseIP(host).IsLoopback()
}

func matchingOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return r.Header.Get("Sec-Fetch-Site") != "cross-site"
	}
	parsed, err := url.Parse(origin)
	if err != nil || parsed.User != nil || parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return false
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return parsed.Scheme == scheme && strings.EqualFold(parsed.Host, r.Host)
}

type statusResponse struct {
	Version         string  `json:"version"`
	EngineAvailable bool    `json:"engineAvailable"`
	Timezone        string  `json:"timezone"`
	Username        *string `json:"username"`
}

func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	timezone, username, err := s.store.Settings(r.Context())
	if err != nil {
		StoreError(w, err)
		return
	}
	if timezone == "" {
		timezone = s.config.DefaultTimezone
	}
	var savedUsername *string
	if username != "" {
		savedUsername = &username
	}
	WriteJSON(w, http.StatusOK, statusResponse{
		Version: s.config.Version, EngineAvailable: s.config.EngineAvailable, Timezone: timezone, Username: savedUsername,
	})
}

func (s *Server) updateSettings(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Timezone *string         `json:"timezone"`
		Username json.RawMessage `json:"username"`
	}
	if !Decode(w, r, &input) {
		return
	}
	if input.Timezone != nil {
		if _, err := time.LoadLocation(*input.Timezone); err != nil || *input.Timezone == "" {
			WriteError(w, http.StatusBadRequest, "invalid_timezone", "Use a valid IANA timezone.", false)
			return
		}
	}
	var username *string
	if input.Username != nil {
		var value string
		if err := json.Unmarshal(input.Username, &value); err != nil {
			WriteError(w, http.StatusBadRequest, "invalid_username", "Enter a valid Chess.com username.", false)
			return
		}
		trimmed := strings.TrimSpace(value)
		if trimmed != "" && !ValidUsername(trimmed) {
			WriteError(w, http.StatusBadRequest, "invalid_username", "Enter a valid Chess.com username.", false)
			return
		}
		username = &trimmed
	}
	if err := s.store.SetSettings(r.Context(), input.Timezone, username); err != nil {
		StoreError(w, err)
		return
	}
	s.status(w, r)
}

func ValidUsername(username string) bool {
	if len(username) == 0 || len(username) > 32 {
		return false
	}
	for _, letter := range username {
		if !(letter >= 'a' && letter <= 'z' || letter >= 'A' && letter <= 'Z' ||
			letter >= '0' && letter <= '9' || letter == '-' || letter == '_') {
			return false
		}
	}
	return true
}

func (s *Server) importPGN(w http.ResponseWriter, r *http.Request) {
	var input struct {
		PGN         string  `json:"pgn"`
		PlayerColor *string `json:"playerColor"`
	}
	if !Decode(w, r, &input) {
		return
	}
	if len(input.PGN) > 1<<20 {
		WriteError(w, http.StatusBadRequest, "invalid_pgn", "Use a PGN smaller than 1 MB.", false)
		return
	}
	imported, err := game.ParsePGN(input.PGN, input.PlayerColor)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_pgn", err.Error(), false)
		return
	}
	if input.PlayerColor == nil {
		_, username, err := s.store.Settings(r.Context())
		if err != nil {
			StoreError(w, err)
			return
		}
		imported.AssignColor(InferColor(username, imported.White, imported.Black))
	}
	stored, existing, err := s.store.AddGame(r.Context(), imported)
	if err != nil {
		StoreError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, struct {
		GameID   string `json:"gameId"`
		Existing bool   `json:"existing"`
	}{GameID: stored.ID, Existing: existing})
}

func InferColor(username, white, black string) *string {
	if username == "" {
		return nil
	}
	switch {
	case strings.EqualFold(username, white) && !strings.EqualFold(username, black):
		color := "white"
		return &color
	case strings.EqualFold(username, black) && !strings.EqualFold(username, white):
		color := "black"
		return &color
	default:
		return nil
	}
}

func (s *Server) listGames(w http.ResponseWriter, r *http.Request) {
	limit, err := queryInt(r, "limit", 20, 1, 100)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_pagination", err.Error(), false)
		return
	}
	offset, err := queryInt(r, "offset", 0, 0, 1<<30)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_pagination", err.Error(), false)
		return
	}
	query := r.URL.Query()
	source, review := query.Get("source"), query.Get("reviewStatus")
	color, result := query.Get("playerColor"), query.Get("result")
	from, to := query.Get("from"), query.Get("to")
	for _, date := range []string{from, to} {
		if _, err := time.Parse(time.DateOnly, date); date != "" && err != nil {
			WriteError(w, 400, "invalid_filter", "Use dates in YYYY-MM-DD format.", false)
			return
		}
	}
	if (color != "" && color != "white" && color != "black") ||
		(result != "" && result != "win" && result != "loss" && result != "draw" && result != "unknown") ||
		(to != "" && from > to) ||
		(source != "" && source != "pgn" && source != "chesscom") ||
		(review != "" && review != "unreviewed" && review != "in_progress" && review != "complete") {
		WriteError(w, http.StatusBadRequest, "invalid_filter", "Check the game filters and date range.", false)
		return
	}
	items, total, err := s.store.ListGames(r.Context(), limit, offset, sqlite.GameFilter{Source: source, ReviewStatus: review, PlayerColor: color, Result: result, From: from, To: to})
	if err != nil {
		StoreError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, struct {
		Items  []game.Summary `json:"items"`
		Total  int            `json:"total"`
		Limit  int            `json:"limit"`
		Offset int            `json:"offset"`
	}{Items: items, Total: total, Limit: limit, Offset: offset})
}

func (s *Server) getGame(w http.ResponseWriter, r *http.Request) {
	g, err := s.store.GetGame(r.Context(), r.PathValue("id"))
	if err != nil {
		StoreError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, g)
}

func (s *Server) updatePlayerColor(w http.ResponseWriter, r *http.Request) {
	var input struct {
		PlayerColor string `json:"playerColor"`
	}
	if !Decode(w, r, &input) {
		return
	}
	if input.PlayerColor != "white" && input.PlayerColor != "black" {
		WriteError(w, http.StatusBadRequest, "invalid_player_color", "Choose White or Black.", false)
		return
	}
	g, err := s.store.UpdatePlayerColor(r.Context(), r.PathValue("id"), input.PlayerColor)
	if err != nil {
		StoreError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, g)
}

func (s *Server) listJobs(w http.ResponseWriter, r *http.Request) {
	records, err := s.jobs.List(r.Context())
	if err != nil {
		StoreError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, struct {
		Items []jobs.Job `json:"items"`
	}{Items: records})
}

func (s *Server) getJob(w http.ResponseWriter, r *http.Request) {
	job, err := s.jobs.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		StoreError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, job)
}

func (s *Server) cancelJob(w http.ResponseWriter, r *http.Request) {
	job, err := s.jobs.Cancel(r.Context(), r.PathValue("id"))
	if err != nil {
		StoreError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, job)
}

func queryInt(r *http.Request, name string, fallback, min, max int) (int, error) {
	value := r.URL.Query().Get(name)
	if value == "" {
		return fallback, nil
	}
	number, err := strconv.Atoi(value)
	if err != nil || number < min || number > max {
		return 0, fmt.Errorf("%s must be between %d and %d", name, min, max)
	}
	return number, nil
}

func Decode(w http.ResponseWriter, r *http.Request, target any) bool {
	contentType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || contentType != "application/json" {
		WriteError(w, http.StatusBadRequest, "invalid_json", "Send a JSON request body.", false)
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_json", "Send a valid JSON request body.", false)
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		WriteError(w, http.StatusBadRequest, "invalid_json", "Send exactly one JSON value.", false)
		return false
	}
	return true
}

func WriteJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		slog.Warn("write chess lab response", "error", err)
	}
}

func WriteError(w http.ResponseWriter, status int, code, message string, retryable bool) {
	WriteJSON(w, status, &jobs.Failure{Code: code, Message: message, Retryable: retryable})
}

func StoreError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, sqlite.ErrNotFound):
		WriteError(w, http.StatusNotFound, "not_found", "This resource was not found.", false)
	case errors.Is(err, sqlite.ErrConflict):
		WriteError(w, http.StatusConflict, "conflict", err.Error(), false)
	default:
		slog.Error("chess lab database operation failed", "error", err)
		WriteError(w, http.StatusServiceUnavailable, "storage_unavailable", "Local storage is temporarily unavailable.", true)
	}
}
