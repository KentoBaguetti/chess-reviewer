// Package classification describes tactical evidence in the two verified lines.
package classification

import (
	"slices"

	"chesslab/internal/analysis"
	"chesslab/internal/game"
)

type Result struct {
	Severity string   `json:"severity"`
	Miss     bool     `json:"miss"`
	Loss     float64  `json:"loss"`
	Themes   []string `json:"themes"`
}

func Classify(e analysis.Evidence) Result {
	r := Result{Loss: e.ExpectedLoss(), Severity: "Inaccuracy", Themes: []string{}}
	best, played := e.Better.Score.Mate, e.Played.Score.Mate
	allowed := played != nil && *played < 0 && (best == nil || *best >= 0)
	switch {
	case allowed || r.Loss >= .30-1e-9:
		r.Severity = "Blunder"
	case r.Loss >= .15-1e-9:
		r.Severity = "Mistake"
	}
	if best != nil && *best > 0 && (played == nil || *played <= 0) {
		r.add("Missed mating chances")
		r.Miss = true
	}
	if allowed {
		r.add("Avoiding forced mate")
	}
	root, err := game.ParseFEN(e.FEN)
	if err != nil || len(e.Played.Moves) == 0 || len(e.Better.Moves) == 0 || e.Better.Moves[0] == e.Played.Moves[0] {
		return r
	}
	better, ok := trace(root, e.Better.Moves)
	actual, valid := trace(root, e.Played.Moves)
	if !ok || !valid {
		return r
	}
	if r.Miss && better.backRankMate() || allowed && actual.backRankMate() {
		r.add("Back-rank mate")
	}
	// Require a material swing that survives the immediate exchange.
	if better.gain > 0 && better.gain > actual.gain {
		if r.patterns(better, 0) {
			r.Miss = true
		}
		// Both lines start on the same board. A different attacker can
		// still take the same victim, even via en passant.
		if better.captures[0] != "" && better.captures[0] != actual.captures[0] {
			r.add("Missed capture")
			r.Miss = true
		}
		first := better.moves[0]
		if len(first) == 5 && len(actual.moves[0]) != 5 &&
			(len(better.captures) == 1 || better.captures[1] != first[2:4]) {
			r.add("Missed promotion")
			r.Miss = true
		}
	}
	if actual.gain < 0 && actual.gain < better.gain {
		r.patterns(actual, 1)
	}
	return r
}

func (r *Result) add(theme string) {
	if !slices.Contains(r.Themes, theme) {
		r.Themes = append(r.Themes, theme)
	}
}

type line struct {
	moves    []string
	boards   []game.Position
	captures []string // victim square per ply, empty for a quiet move
	gain     int
}

func value(p byte) int {
	switch p | 32 {
	case 'p':
		return 1
	case 'n', 'b':
		return 3
	case 'r':
		return 5
	case 'q':
		return 9
	case 'k':
		return 100
	}
	return 0
}

func trace(p game.Position, moves []string) (line, bool) {
	l := line{moves: moves[:min(len(moves), 6)], boards: []game.Position{p}}
	for i, m := range l.moves {
		next, err := p.PlayUCI(m)
		if err != nil {
			return line{}, false
		}
		victim := ""
		if p.PieceAt(m[2:4]) != 0 {
			victim = m[2:4]
		} else if value(p.PieceAt(m[:2])) == 1 && m[0] != m[2] {
			// A legal diagonal pawn move to an empty square is en passant.
			victim = m[2:3] + m[1:2]
		}
		l.captures = append(l.captures, victim)
		gain := value(p.PieceAt(victim))
		if len(m) == 5 {
			gain += value(m[4]) - 1
		}
		if i%2 == 0 {
			l.gain += gain
		} else {
			l.gain -= gain
		}
		l.boards = append(l.boards, next)
		p = next
	}
	return l, true
}

// patterns looks for a capture or a threat followed by a concrete payoff.
func (r *Result) patterns(l line, i int) bool {
	if len(l.moves) <= i {
		return false
	}
	move := l.moves[i]
	to := move[2:4]
	after := l.boards[i+1]
	piece := after.PieceAt(to)
	found := false
	if len(l.moves) > i+2 {
		follow := l.moves[i+2]
		target := follow[2:4]
		victim := l.boards[i+2].PieceAt(target)
		if value(victim) >= 3 && after.PieceAt(target) == victim {
			if follow[:2] == to {
				targets := after.AttackTargets(to)
				if slices.Contains(targets, target) && len(targets) >= 2 {
					name := map[byte]string{'n': "Knight fork", 'p': "Pawn fork", 'q': "Queen fork"}[piece|32]
					if name == "" {
						name = "Double attack"
					}
					r.add(name)
					found = true
				}
				if kind := after.LineTactic(to, target); kind != "" {
					r.add(kind)
					found = true
				}
			} else if slices.Contains(after.AttackTargets(follow[:2]), target) && !slices.Contains(l.boards[i].AttackTargets(follow[:2]), target) {
				r.add("Discovered attack")
				found = true
			}
		}
	}
	if i == 1 && l.captures[i] != "" {
		if l.moves[0][2:4] == l.captures[i] && l.captures[0] != "" {
			r.add("Unfavorable exchange")
		} else {
			recapture := slices.ContainsFunc(after.LegalMoves(), func(m string) bool { return m[2:4] == to })
			if !recapture {
				r.add("Hanging piece")
			} else {
				r.add("Material loss")
			}
		}
		found = true
	}
	return found
}

func (l line) backRankMate() bool {
	final := l.boards[len(l.moves)]
	outcome, terminal := final.Terminal()
	if !terminal || outcome == "1/2-1/2" {
		return false
	}
	rank := "1"
	if final.Side() == "black" {
		rank = "8"
	}
	to := l.moves[len(l.moves)-1][2:4]
	piece := final.PieceAt(to) | 32
	if (piece != 'r' && piece != 'q') || to[1:] != rank {
		return false
	}
	for _, sq := range final.AttackTargets(to) {
		if sq[1:] == rank && value(final.PieceAt(sq)) == 100 {
			return true
		}
	}
	return false
}
