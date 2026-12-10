package workflow

import (
	"context"
	"errors"
	"net/http"
	"time"

	"chesslab/internal/api"
)

func (h *HTTP) startPlay(w http.ResponseWriter, r *http.Request) {
	var input PlayStart
	if !api.Decode(w, r, &input) {
		return
	}
	if !validRequestID(input.RequestID) || (input.GameID == "") == (input.PromptID == "") ||
		input.Ply < 0 || (input.PromptID != "" && input.Ply != 0) ||
		(input.Rating != 0 && (input.Rating < 100 || input.Rating > 5000)) {
		api.WriteError(w, http.StatusBadRequest, "invalid_play_start", "Choose a source position and a valid rating.", false)
		return
	}
	ctx := r.Context()
	if prior, err := priorPlay(ctx, h.store.db, input); !errors.Is(err, ErrNotFound) {
		write(w, prior, err)
		return
	}
	id, ply, color, err := h.store.playSource(ctx, input)
	if err != nil {
		write(w, nil, err)
		return
	}
	source, err := h.games.GetGame(ctx, id)
	if err != nil {
		write(w, nil, err)
		return
	}
	record, err := newPlayRecord(source, ply, color, input.Rating)
	if err != nil {
		write(w, nil, err)
		return
	}
	history, err := replayContinuation(record)
	if err != nil {
		write(w, nil, err)
		return
	}
	if result, _ := history.result(); result != "*" {
		write(w, nil, errPlayTerminal)
		return
	}
	opponent, ok := h.analysis.engine.(ratedEngine)
	if !ok {
		write(w, nil, errPlayEngine)
		return
	}
	moveCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	ratings, err := opponent.RatingRange(moveCtx)
	if err != nil {
		write(w, nil, errors.Join(errPlayEngine, err))
		return
	}
	record.TargetRating, record.EngineRating, err = pickEngineRating(record.PlayerRating, ratings)
	if err != nil {
		write(w, nil, err)
		return
	}
	if err := record.reply(moveCtx, &history, opponent); err != nil {
		write(w, nil, err)
		return
	}
	view, err := h.store.savePlay(ctx, input, record)
	write(w, view, err)
}

func (h *HTTP) getPlay(w http.ResponseWriter, r *http.Request) {
	record, _, err := loadPlay(h.store.db.QueryRowContext(r.Context(),
		"SELECT state,'' FROM lab_play_games WHERE id=?", r.PathValue("id")))
	write(w, record.PlayView, err)
}

func (h *HTTP) turnPlay(w http.ResponseWriter, r *http.Request) {
	var input PlayTurn
	if !api.Decode(w, r, &input) {
		return
	}
	if !validRequestID(input.RequestID) || input.Version < 0 ||
		!((input.Action == "move" && validMove.MatchString(input.Move)) || (input.Action == "resign" && input.Move == "")) {
		api.WriteError(w, http.StatusBadRequest, "invalid_play_turn", "Submit a move or resign with the current game version.", false)
		return
	}
	ctx := r.Context()
	record, repeated, err := loadPlayTurn(ctx, h.store.db, r.PathValue("id"), input)
	if err != nil || repeated {
		write(w, record.PlayView, err)
		return
	}
	if input.Action == "resign" {
		record.Result, record.EndReason = "0-1", "resignation"
		if record.PlayerColor == "black" {
			record.Result = "1-0"
		}
	} else if err := h.playMove(ctx, &record, input.Move); err != nil {
		write(w, nil, err)
		return
	}
	view, err := h.store.savePlayTurn(ctx, record, input)
	write(w, view, err)
}

func (h *HTTP) playMove(ctx context.Context, record *playRecord, move string) error {
	history, err := replayContinuation(*record)
	if err != nil {
		return err
	}
	if history.board.Side() != record.PlayerColor {
		return ErrConflict
	}
	if err := record.apply(&history, move); err != nil {
		return err
	}
	if record.Result != "*" {
		return nil
	}
	opponent, ok := h.analysis.engine.(ratedEngine)
	if !ok {
		return errPlayEngine
	}
	moveCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	return record.reply(moveCtx, &history, opponent)
}
