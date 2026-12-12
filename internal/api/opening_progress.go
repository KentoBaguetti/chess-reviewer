package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
)

type openingCard struct {
	Last   string `json:"last"`
	Due    string `json:"due"`
	Streak int    `json:"streak"`
	Misses int    `json:"misses"`
}

type openingProgress struct {
	Today   string                 `json:"today"`
	Cards   map[string]openingCard `json:"cards"`
	Choices map[string]string      `json:"choices"`
}

type openingUpdate struct {
	Key    string `json:"key"`
	Grade  string `json:"grade,omitempty"`
	Choice string `json:"choice,omitempty"`
}

// Only the first recall on a due day can advance a card. Studying the
// answer or repeating the same sequence cannot earn another interval.
func (c openingCard) review(now time.Time, grade string) openingCard {
	today := now.Format(time.DateOnly)
	if c.Last == today {
		if c.Due == today && grade != "miss" {
			c.Due = now.AddDate(0, 0, 1).Format(time.DateOnly)
		}
		return c
	}
	if c.Due > today && grade == "correct" {
		return c
	}
	c.Last = today
	days := 1
	switch grade {
	case "miss":
		c.Streak = 0
		c.Misses++
		days = 0
	case "hint":
		c.Streak = 0
	case "correct":
		intervals := [...]int{3, 7, 14, 30}
		days = intervals[min(max(c.Streak, 0), len(intervals)-1)]
		c.Streak = min(c.Streak+1, len(intervals))
	}
	c.Due = now.AddDate(0, 0, days).Format(time.DateOnly)
	return c
}

// One versioned study profile in settings is included in existing backups.
// Read-modify-write inside a transaction so tabs cannot lose each other's cards.
func (s *Server) openingProgress(w http.ResponseWriter, r *http.Request) {
	var update openingUpdate
	write := r.Method == http.MethodPost
	if write {
		if !Decode(w, r, &update) {
			return
		}
		grade := update.Grade == "correct" || update.Grade == "hint" || update.Grade == "miss"
		choice := update.Choice == "primary" || update.Choice == "secondary" || update.Choice == "off"
		if strings.TrimSpace(update.Key) == "" || len(update.Key) > 256 || !(grade && update.Choice == "" || choice && update.Grade == "") {
			WriteError(w, 400, "invalid_opening_review", "Choose a position and a review result or repertoire preference.", false)
			return
		}
	}
	ctx := r.Context()
	zone, _, err := s.store.Settings(ctx)
	if err != nil {
		StoreError(w, err)
		return
	}
	if zone == "" {
		zone = s.config.DefaultTimezone
	}
	location, err := time.LoadLocation(zone)
	if err != nil {
		StoreError(w, err)
		return
	}
	now := time.Now().In(location)
	tx, err := s.store.DB().BeginTx(ctx, nil)
	if err != nil {
		StoreError(w, err)
		return
	}
	defer tx.Rollback()
	var data string
	var profile openingProgress
	err = tx.QueryRowContext(ctx, "SELECT value FROM settings WHERE key='openings.v1'").Scan(&data)
	if err == nil {
		err = json.Unmarshal([]byte(data), &profile)
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		StoreError(w, err)
		return
	}
	profile.Today = now.Format(time.DateOnly)
	if profile.Cards == nil {
		profile.Cards = map[string]openingCard{}
	}
	if profile.Choices == nil {
		profile.Choices = map[string]string{}
	}
	if write {
		if update.Choice != "" {
			profile.Choices[update.Key] = update.Choice
		} else {
			profile.Cards[update.Key] = profile.Cards[update.Key].review(now, update.Grade)
		}
		raw, err := json.Marshal(profile)
		if err != nil {
			StoreError(w, err)
			return
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO settings(key,value) VALUES('openings.v1',?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", string(raw)); err != nil {
			StoreError(w, err)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		StoreError(w, err)
		return
	}
	WriteJSON(w, 200, profile)
}
