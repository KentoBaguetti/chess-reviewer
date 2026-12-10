// Package coaching turns verified move evidence into local feedback.
package coaching

import (
	"fmt"
	"strings"

	"chesslab/internal/analysis"
	"chesslab/internal/game"
)

type Feedback struct {
	PlayedLine  []string `json:"playedLine"`
	PlayedSAN   []string `json:"playedSAN"`
	ReplySource string   `json:"replySource"`
	BetterLine  []string `json:"betterLine"`
	BetterSAN   []string `json:"betterSAN"`
	Explanation string   `json:"explanation"`
}

type Provider interface {
	Explain(analysis.Evidence) Feedback
}

type Templates struct{}

func Explain(evidence analysis.Evidence) Feedback {
	return Templates{}.Explain(evidence)
}

func (Templates) Explain(evidence analysis.Evidence) Feedback {
	feedback := Feedback{
		PlayedLine:  cloneMoves(evidence.Played.Moves),
		ReplySource: "engine",
		BetterLine:  cloneMoves(evidence.Better.Moves),
		Explanation: "Compare the two verified continuations.",
	}
	// Keep the original game continuation when it contains the verified reply.
	if sameReply(evidence.GameLine, evidence.Played.Moves) {
		feedback.PlayedLine = cloneMoves(evidence.GameLine)
		feedback.ReplySource = "game"
	}
	feedback.PlayedSAN = variationSAN(evidence.FEN, feedback.PlayedLine)
	feedback.BetterSAN = variationSAN(evidence.FEN, feedback.BetterLine)
	if len(feedback.PlayedLine) == 0 || len(feedback.BetterLine) == 0 {
		return feedback
	}
	playedMove, betterMove := feedback.PlayedSAN[0], feedback.BetterSAN[0]
	if mate := evidence.Better.Score.Mate; mate != nil && *mate > 0 {
		if *mate == 1 {
			feedback.Explanation = fmt.Sprintf("%s delivers checkmate.", betterMove)
		} else {
			feedback.Explanation = fmt.Sprintf("Stockfish finds a forced mate in %d with %s.", *mate, betterMove)
		}
		return feedback
	}
	if mate := evidence.Played.Score.Mate; mate != nil && *mate < 0 {
		feedback.Explanation = fmt.Sprintf("After %s, Stockfish finds a forced mate for the opponent in %d.", playedMove, -*mate)
		return feedback
	}
	if len(feedback.PlayedLine) >= 2 {
		reply := feedback.PlayedSAN[1]
		if piece := capturedByReply(evidence.FEN, feedback.PlayedLine[0], feedback.PlayedLine[1]); piece != "" {
			feedback.Explanation = fmt.Sprintf("After %s, %s captures a %s. Compare the position after %s.", playedMove, reply, piece, betterMove)
			return feedback
		}
		feedback.Explanation = fmt.Sprintf("After %s, the reply in this line is %s. Stockfish gives %s the higher expected score.", playedMove, reply, betterMove)
		return feedback
	}
	feedback.Explanation = fmt.Sprintf("Stockfish gives %s a higher expected score than %s.", betterMove, playedMove)
	return feedback
}

func variationSAN(fen string, moves []string) []string {
	notation := cloneMoves(moves)
	position, err := game.ParseFEN(fen)
	if err != nil {
		return notation
	}
	for i, move := range moves {
		san, err := position.SAN(move)
		if err != nil {
			break
		}
		notation[i] = san
		position, err = position.PlayUCI(move)
		if err != nil {
			break
		}
	}
	return notation
}

func sameReply(gameLine, engineLine []string) bool {
	if len(gameLine) == 0 || len(engineLine) == 0 || gameLine[0] != engineLine[0] {
		return false
	}
	if len(engineLine) == 1 {
		return len(gameLine) == 1
	}
	return len(gameLine) >= 2 && gameLine[1] == engineLine[1]
}

func cloneMoves(moves []string) []string {
	return append([]string{}, moves...)
}

func capturedByReply(fen, first, reply string) string {
	if len(reply) < 4 {
		return ""
	}
	board, err := game.ParseFEN(fen)
	if err != nil {
		return ""
	}
	board, err = board.PlayUCI(first)
	if err != nil {
		return ""
	}
	if _, err := board.PlayUCI(reply); err != nil {
		return ""
	}
	capture := board.PieceAt(reply[2:4])
	if capture == 0 && strings.ContainsRune("Pp", rune(board.PieceAt(reply[:2]))) && reply[0] != reply[2] {
		// In a legal line, a pawn moving diagonally to an empty square is en passant.
		return "pawn"
	}
	switch capture {
	case 'P', 'p':
		return "pawn"
	case 'N', 'n':
		return "knight"
	case 'B', 'b':
		return "bishop"
	case 'R', 'r':
		return "rook"
	case 'Q', 'q':
		return "queen"
	default:
		return ""
	}
}
