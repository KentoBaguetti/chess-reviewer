package workflow

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"chesslab/internal/analysis"
	"chesslab/internal/api"
	"chesslab/internal/game"
)

var errOpeningFEN = errors.New("invalid opening position")

// Unlike replay, these positions arrive directly from the browser. Check
// material and claimed castling rights before sending a canonical FEN to UCI.
func openingPosition(fen string) (game.Position, error) {
	if len(fen) > 128 {
		return game.Position{}, errOpeningFEN
	}
	board, err := game.ParseFEN(fen)
	if err != nil {
		return game.Position{}, errOpeningFEN
	}
	fields := strings.Fields(board.FEN())
	var white, black int
	for _, p := range fields[0] {
		switch {
		case p >= 'A' && p <= 'Z':
			white++
		case p >= 'a' && p <= 'z':
			black++
		}
	}
	if white > 16 || black > 16 || strings.Count(fields[0], "p") > 8 || strings.Count(fields[0], "P") > 8 ||
		len(fields[4]) > 3 || len(fields[5]) > 6 {
		return game.Position{}, errOpeningFEN
	}
	if target := fields[3]; target != "-" {
		file := target[:1]
		if (board.Side() == "white" && (board.PieceAt(file+"5") != 'p' || board.PieceAt(file+"7") != 0)) ||
			(board.Side() == "black" && (board.PieceAt(file+"4") != 'P' || board.PieceAt(file+"2") != 0)) {
			return game.Position{}, errOpeningFEN
		}
	}
	for _, side := range []struct {
		right, kingSquare, rookSquare string
		king, rook                    byte
	}{
		{"K", "e1", "h1", 'K', 'R'}, {"Q", "e1", "a1", 'K', 'R'},
		{"k", "e8", "h8", 'k', 'r'}, {"q", "e8", "a8", 'k', 'r'},
	} {
		if strings.Contains(fields[2], side.right) &&
			(board.PieceAt(side.kingSquare) != side.king || board.PieceAt(side.rookSquare) != side.rook) {
			return game.Position{}, errOpeningFEN
		}
	}
	if _, terminal := board.Terminal(); terminal {
		return game.Position{}, errPlayTerminal
	}
	return board, nil
}

type openingEvaluation struct {
	SAN  string  `json:"san"`
	FEN  string  `json:"fen"`
	Loss float64 `json:"loss"`
}

func (h *HTTP) evaluateOpening(w http.ResponseWriter, r *http.Request) {
	var input struct {
		FEN  string `json:"fen"`
		Move string `json:"move"`
	}
	if !api.Decode(w, r, &input) {
		return
	}
	board, err := openingPosition(input.FEN)
	if err != nil {
		write(w, nil, err)
		return
	}
	if !validMove.MatchString(input.Move) {
		write(w, nil, analysis.ErrIllegalMove)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	played, loss, err := analysis.EvaluateOpening(ctx, h.analysis.engine, board, input.Move)
	if errors.Is(err, analysis.ErrIllegalMove) {
		write(w, nil, err)
		return
	}
	if err != nil {
		api.WriteError(w, http.StatusServiceUnavailable, "opening_engine_unavailable", "Stockfish couldn’t evaluate this move. Check the engine and try again.", true)
		return
	}
	api.WriteJSON(w, http.StatusOK, openingEvaluation{played.SAN, played.FEN, loss})
}
