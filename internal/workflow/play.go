package workflow

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"math/big"
	"slices"

	"chesslab/internal/analysis"
	"chesslab/internal/engine"
	"chesslab/internal/game"
)

const playSchema = `
CREATE TABLE lab_play_games (
	id TEXT PRIMARY KEY,
	start_id TEXT NOT NULL UNIQUE,
	game_id TEXT NOT NULL REFERENCES games(id) ON DELETE CASCADE,
	start_request TEXT NOT NULL,
	state TEXT NOT NULL,
	last_request TEXT
);
CREATE INDEX lab_play_source ON lab_play_games(game_id);`

// Opening continuations have no imported game. Keep the foreign key and
// cascading deletes intact for games that did start from a replay or prompt.
const openingPlaySchema = `
CREATE TABLE lab_play_games_v7 (
	id TEXT PRIMARY KEY,
	start_id TEXT NOT NULL UNIQUE,
	game_id TEXT REFERENCES games(id) ON DELETE CASCADE,
	start_request TEXT NOT NULL,
	state TEXT NOT NULL,
	last_request TEXT
);
INSERT INTO lab_play_games_v7 SELECT id,start_id,game_id,start_request,state,last_request FROM lab_play_games;
DROP TABLE lab_play_games;
ALTER TABLE lab_play_games_v7 RENAME TO lab_play_games;
CREATE INDEX lab_play_source ON lab_play_games(game_id);`

var (
	errPlayRating   = errors.New("a player rating is required")
	errPlayTerminal = errors.New("the starting position is already game over")
	errPlayPosition = errors.New("the starting position is outside the source game")
	errPlayEngine   = errors.New("Stockfish could not play the next move")
)

type PlayStart struct {
	RequestID   string `json:"requestId"`
	GameID      string `json:"gameId,omitempty"`
	PromptID    string `json:"promptId,omitempty"`
	Ply         int    `json:"ply,omitempty"`
	Rating      int    `json:"rating,omitempty"`
	FEN         string `json:"fen,omitempty"`
	PlayerColor string `json:"playerColor,omitempty"`
}

type PlayTurn struct {
	RequestID string `json:"requestId"`
	Version   int    `json:"version"`
	Action    string `json:"action"`
	Move      string `json:"move,omitempty"`
}

type PlayView struct {
	ID           string      `json:"id"`
	GameID       string      `json:"gameId"`
	OpeningFEN   string      `json:"openingFen,omitempty"`
	StartPly     int         `json:"startPly"`
	FEN          string      `json:"fen"`
	PlayerColor  string      `json:"playerColor"`
	PlayerRating int         `json:"playerRating"`
	TargetRating int         `json:"targetRating"`
	EngineRating int         `json:"engineRating"`
	Line         []game.Move `json:"line"`
	Version      int         `json:"version"`
	Result       string      `json:"result"`
	EndReason    string      `json:"endReason,omitempty"`
}

type playRecord struct {
	PlayView
	InitialFEN string   `json:"initialFen"`
	Prefix     []string `json:"prefix"`
}

type ratedEngine interface {
	engine.Evaluator
	RatingRange(context.Context) (engine.RatingRange, error)
}

func pickEngineRating(player int, ratings engine.RatingRange) (target, actual int, err error) {
	if ratings.Min <= 0 || ratings.Max < ratings.Min {
		return 0, 0, errPlayEngine
	}
	low, high := (player*130+99)/100, player*160/100
	// Use the supported part of the requested range whenever it overlaps.
	if minRating, maxRating := max(low, ratings.Min), min(high, ratings.Max); minRating <= maxRating {
		low, high = minRating, maxRating
	}
	offset, err := rand.Int(rand.Reader, big.NewInt(int64(high-low+1)))
	if err != nil {
		return 0, 0, err
	}
	target = low + int(offset.Int64())
	return target, min(max(target, ratings.Min), ratings.Max), nil
}

type playHistory struct {
	board game.Position
	seen  map[string]int
	moves []string
}

func replayContinuation(record playRecord) (playHistory, error) {
	board, err := game.ParseFEN(record.InitialFEN)
	if err != nil {
		return playHistory{}, err
	}
	history := playHistory{board: board, seen: map[string]int{board.RepetitionKey(): 1}, moves: slices.Clone(record.Prefix)}
	for _, move := range record.Line {
		history.moves = append(history.moves, move.UCI)
	}
	for _, move := range history.moves {
		history.board, err = history.board.PlayUCI(move)
		if err != nil {
			return playHistory{}, err
		}
		history.seen[history.board.RepetitionKey()]++
	}
	return history, nil
}

func (history playHistory) result() (string, string) {
	if result, terminal := history.board.Terminal(); terminal {
		if result == "1/2-1/2" {
			return result, "draw"
		}
		return result, "checkmate"
	}
	if history.seen[history.board.RepetitionKey()] >= 5 {
		return "1/2-1/2", "repetition"
	}
	return "*", ""
}

func (record *playRecord) apply(history *playHistory, move string) error {
	played, next, err := history.board.PlayMove(move, record.StartPly+len(record.Line)+1)
	if err != nil {
		return errors.Join(analysis.ErrIllegalMove, err)
	}
	history.board = next
	history.moves = append(history.moves, move)
	history.seen[next.RepetitionKey()]++
	record.Line = append(record.Line, played)
	record.FEN = played.FEN
	record.Result, record.EndReason = history.result()
	return nil
}

// An active continuation always rests on the player's turn. Keep any
// initial engine reply when taking back the last player move and its reply.
func (record *playRecord) undo() error {
	if len(record.Line) < 2 {
		return ErrConflict
	}
	record.Line = record.Line[:len(record.Line)-2]
	history, err := replayContinuation(*record)
	if err != nil {
		return err
	}
	record.FEN = history.board.FEN()
	return nil
}

func (record *playRecord) reply(ctx context.Context, history *playHistory, opponent ratedEngine) error {
	if record.Result != "*" || history.board.Side() == record.PlayerColor {
		return nil
	}
	result, err := opponent.Search(ctx, engine.Request{InitialFEN: record.InitialFEN, Moves: history.moves, Depth: 12, Elo: record.EngineRating, Interactive: true})
	if err != nil {
		return errors.Join(errPlayEngine, err)
	}
	if err := record.apply(history, result.BestMove); err != nil {
		return errors.Join(errPlayEngine, err)
	}
	return nil
}

func (s *Store) playSource(ctx context.Context, input PlayStart) (string, int, string, error) {
	if input.PromptID == "" {
		return input.GameID, input.Ply, "", nil
	}
	prompt, err := s.Prompt(ctx, input.PromptID)
	if err != nil {
		return "", 0, "", err
	}
	var gameID string
	var ply int
	err = s.db.QueryRowContext(ctx, "SELECT game_id,ply FROM lab_moments WHERE id=?", prompt.ID).Scan(&gameID, &ply)
	return gameID, ply, prompt.Side, notFound(err)
}

func newPlayRecord(source game.Game, ply int, color string, rating int) (playRecord, error) {
	if ply < 0 || ply > len(source.Moves) {
		return playRecord{}, errPlayPosition
	}
	fen := source.InitialFEN
	if ply > 0 {
		fen = source.Moves[ply-1].FEN
	}
	position, err := game.ParseFEN(fen)
	if err != nil {
		return playRecord{}, err
	}
	if color == "" {
		color = position.Side()
		if source.PlayerColor != nil {
			color = *source.PlayerColor
		}
	}
	if rating == 0 {
		source.AssignColor(&color)
		if source.Rating != nil {
			rating = *source.Rating
		}
	}
	if rating < 100 || rating > 5000 {
		return playRecord{}, errPlayRating
	}
	prefix := make([]string, 0, ply)
	for _, move := range source.Moves[:ply] {
		prefix = append(prefix, move.UCI)
	}
	return playRecord{
		PlayView: PlayView{GameID: source.ID, StartPly: ply, FEN: fen, PlayerColor: color,
			PlayerRating: rating, Line: []game.Move{}, Result: "*"},
		InitialFEN: source.InitialFEN, Prefix: prefix,
	}, nil
}

func loadPlay(row scanner) (playRecord, string, error) {
	var record playRecord
	var state, request string
	if err := row.Scan(&state, &request); err != nil {
		return record, "", notFound(err)
	}
	err := json.Unmarshal([]byte(state), &record)
	return record, request, err
}

func priorPlay(ctx context.Context, db querier, input PlayStart) (PlayView, error) {
	record, prior, err := loadPlay(db.QueryRowContext(ctx, "SELECT state,start_request FROM lab_play_games WHERE start_id=?", input.RequestID))
	if err != nil {
		return PlayView{}, err
	}
	raw, err := json.Marshal(input)
	if err != nil {
		return PlayView{}, err
	}
	if prior != string(raw) {
		return PlayView{}, ErrConflict
	}
	return record.PlayView, nil
}

func (s *Store) savePlay(ctx context.Context, input PlayStart, record playRecord) (PlayView, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return PlayView{}, err
	}
	defer tx.Rollback()
	if prior, err := priorPlay(ctx, tx, input); !errors.Is(err, ErrNotFound) {
		return prior, err
	}
	record.ID, err = newID()
	if err != nil {
		return PlayView{}, err
	}
	raw, err := json.Marshal(record)
	if err != nil {
		return PlayView{}, err
	}
	request, err := json.Marshal(input)
	if err != nil {
		return PlayView{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO lab_play_games(id,start_id,game_id,start_request,state)
		VALUES(?,?,NULLIF(?,''),?,?)`, record.ID, input.RequestID, record.GameID, string(request), string(raw)); err != nil {
		return PlayView{}, err
	}
	return record.PlayView, tx.Commit()
}

func loadPlayTurn(ctx context.Context, db querier, id string, turn PlayTurn) (playRecord, bool, error) {
	record, prior, err := loadPlay(db.QueryRowContext(ctx, "SELECT state,COALESCE(last_request,'') FROM lab_play_games WHERE id=?", id))
	if err != nil {
		return record, false, err
	}
	if prior != "" {
		var last PlayTurn
		if err := json.Unmarshal([]byte(prior), &last); err != nil {
			return record, false, err
		}
		if last.RequestID == turn.RequestID {
			if last != turn {
				return record, false, ErrConflict
			}
			return record, true, nil
		}
	}
	if record.Version != turn.Version || record.Result != "*" {
		return record, false, ErrConflict
	}
	return record, false, nil
}

func (s *Store) savePlayTurn(ctx context.Context, record playRecord, turn PlayTurn) (PlayView, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return PlayView{}, err
	}
	defer tx.Rollback()
	prior, repeated, err := loadPlayTurn(ctx, tx, record.ID, turn)
	if err != nil || repeated {
		return prior.PlayView, err
	}
	record.Version++
	raw, err := json.Marshal(record)
	if err != nil {
		return PlayView{}, err
	}
	request, err := json.Marshal(turn)
	if err != nil {
		return PlayView{}, err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE lab_play_games SET state=?,last_request=? WHERE id=?", string(raw), string(request), record.ID); err != nil {
		return PlayView{}, err
	}
	return record.PlayView, tx.Commit()
}
