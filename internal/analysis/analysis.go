// Package analysis selects and grades chess decisions using verified engine lines.
package analysis

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"chesslab/internal/engine"
	"chesslab/internal/game"
)

var ErrIllegalMove = errors.New("illegal move")

const maxMoments = 5

type Engine interface {
	engine.Evaluator
	Probe(context.Context) (string, error)
}

type Profile struct {
	ScanDepth            int     `json:"scanDepth"`
	VerifyDepth          int     `json:"verifyDepth"`
	MultiPV              int     `json:"multiPV"`
	CandidateLimit       int     `json:"candidateLimit"`
	LossThreshold        float64 `json:"lossThreshold"`
	AlternativeTolerance float64 `json:"alternativeTolerance"`
}

func DefaultProfile() Profile {
	return Profile{
		ScanDepth: 10, VerifyDepth: 14, MultiPV: 3, CandidateLimit: 12,
		LossThreshold: 0.10, AlternativeTolerance: 0.03,
	}
}

func (p Profile) ID() string {
	return fmt.Sprintf("v2-d%d-d%d-pv%d-n%d-loss%g-tol%g", p.ScanDepth, p.VerifyDepth,
		p.MultiPV, p.CandidateLimit, p.LossThreshold, p.AlternativeTolerance)
}

// Checkpoints are shared across requests with the same engine and search profile.
// Per-position verification evidence uses the starting position, not a player color.
type Checkpoints interface {
	Load(context.Context, Key) (Checkpoint, bool, error)
	Save(context.Context, Key, Checkpoint) error
}

type Key struct {
	GameID  string
	Profile string
	Engine  string
	Kind    string
	Ply     int
}

type Checkpoint struct {
	BestMove string        `json:"bestMove,omitempty"`
	Score    engine.Score  `json:"score"`
	Better   []engine.Line `json:"better,omitempty"`
	Played   *engine.Line  `json:"played,omitempty"`
}

type Analyzer struct {
	engine  Engine
	profile Profile
}

func New(evaluator Engine, profile Profile) *Analyzer {
	return &Analyzer{engine: evaluator, profile: profile}
}

type Result struct {
	Accuracy    Accuracy   `json:"accuracy"`
	GameID      string     `json:"gameId"`
	Engine      string     `json:"engine"`
	Profile     string     `json:"profile"`
	Perspective string     `json:"perspective"`
	Points      []Point    `json:"points"`
	Moments     []Moment   `json:"moments"`
	Strengths   []Strength `json:"strengths"`
}

type Point struct {
	Ply           int      `json:"ply"`
	Centipawns    *int     `json:"centipawns"`
	Mate          *int     `json:"mate"`
	ExpectedScore *float64 `json:"expectedScore"`
}

type Moment struct {
	Ply      int      `json:"ply"`
	Loss     float64  `json:"loss"`
	Evidence Evidence `json:"evidence"`
}

type Evidence struct {
	GameID       string        `json:"gameId"`
	Ply          int           `json:"ply"`
	InitialFEN   string        `json:"initialFen"`
	FEN          string        `json:"fen"`
	History      []string      `json:"history"`
	Side         string        `json:"side"`
	Perspective  string        `json:"perspective"`
	Engine       string        `json:"engine"`
	Profile      Profile       `json:"profile"`
	Better       engine.Line   `json:"better"`
	Played       engine.Line   `json:"played"`
	Alternatives []engine.Line `json:"alternatives"`
	GameLine     []string      `json:"gameLine"`
}

func (a *Analyzer) Analyze(ctx context.Context, record game.Game, store Checkpoints, report func(done, total int, phase string)) (Result, error) {
	if a.profile.ScanDepth <= 0 || a.profile.VerifyDepth < a.profile.ScanDepth ||
		a.profile.CandidateLimit <= 0 || a.profile.MultiPV <= 0 || a.profile.MultiPV > 32 ||
		!(a.profile.LossThreshold > 0 && a.profile.LossThreshold <= 1) ||
		!(a.profile.AlternativeTolerance >= 0 && a.profile.AlternativeTolerance <= 1) {
		return Result{}, errors.New("invalid analysis profile")
	}
	name, err := a.engine.Probe(ctx)
	if err != nil {
		return Result{}, err
	}
	positions, moves, err := replay(record)
	if err != nil {
		return Result{}, err
	}

	result := Result{
		GameID: record.ID, Engine: name, Profile: a.profile.ID(), Perspective: "white",
		Points: make([]Point, 0, len(positions)), Moments: []Moment{}, Strengths: []Strength{},
	}
	key := Key{GameID: record.ID, Profile: result.Profile, Engine: name}
	scores := make([]engine.Score, len(positions))
	bestMoves := make([]string, len(positions))
	total := len(positions) + min(a.profile.CandidateLimit+strengthBudget, len(moves))
	progress := func(done int, phase string) {
		if report != nil {
			report(done, total, phase)
		}
	}
	progress(0, "scanning")
	for ply, position := range positions {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		key.Kind, key.Ply = "scan", ply
		checkpoint, err := cached(ctx, store, key, func() (Checkpoint, error) {
			return a.scan(ctx, record.InitialFEN, moves[:ply], position, name)
		})
		if err != nil {
			return Result{}, fmt.Errorf("scan ply %d: %w", ply, err)
		}
		scores[ply] = checkpoint.Score
		bestMoves[ply] = checkpoint.BestMove
		score := checkpoint.Score
		if position.board.Side() == "black" {
			score = reverse(score)
		}
		point := Point{Ply: ply}
		if score.Bound == "" {
			point.Centipawns, point.Mate, point.ExpectedScore = score.Centipawns, score.Mate, expected(score)
		}
		result.Points = append(result.Points, point)
		progress(ply+1, "scanning")
	}

	player := ""
	if record.PlayerColor != nil {
		player = *record.PlayerColor
	}
	result.Accuracy = measureAccuracy(positions, scores, player, a.profile)
	candidates := shortlist(positions, scores, player, a.profile)
	positives := strengthCandidates(positions, moves, scores, bestMoves, player, a.profile)
	total = len(positions) + len(candidates) + len(positives)
	progress(len(positions), "verifying")
	for i, candidate := range candidates {
		ply := candidate.ply
		key.Kind, key.Ply = "verify", ply
		checkpoint, err := cached(ctx, store, key, func() (Checkpoint, error) {
			return a.verify(ctx, record.InitialFEN, moves[:ply], moves[ply], positions[ply], positions[ply+1], name, false)
		})
		if err != nil {
			return Result{}, fmt.Errorf("verify ply %d: %w", ply, err)
		}
		if moment, eligible := a.moment(record.ID, record.InitialFEN, name, moves, positions[ply], ply, checkpoint); eligible {
			result.Moments = append(result.Moments, moment)
		}
		progress(len(positions)+i+1, "verifying")
	}
	for i, ply := range positives {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		key.Kind, key.Ply = "strength", ply
		checkpoint, err := cached(ctx, store, key, func() (Checkpoint, error) {
			return a.compareChoices(ctx, record.InitialFEN, moves[:ply], positions[ply], name)
		})
		if err != nil {
			return Result{}, fmt.Errorf("compare choices at ply %d: %w", ply, err)
		}
		if strength, ok := a.strength(record.ID, record.InitialFEN, name, moves, positions[ply], ply, checkpoint.Better); ok {
			result.Strengths = append(result.Strengths, strength)
		}
		progress(len(positions)+len(candidates)+i+1, "verifying")
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	result.Moments = distinctMoments(result.Moments)
	result.Strengths = distinctStrengths(result.Strengths)
	return result, nil
}

type position struct {
	board   game.Position
	outcome string
}

func replay(record game.Game) ([]position, []string, error) {
	board, err := game.ParseFEN(record.InitialFEN)
	if err != nil {
		return nil, nil, fmt.Errorf("validate initial position: %w", err)
	}
	positions := make([]position, 0, len(record.Moves)+1)
	moves := make([]string, 0, len(record.Moves))
	repetitions := make(map[string]int)
	add := func() {
		key := board.RepetitionKey()
		repetitions[key]++
		outcome, terminal := board.Terminal()
		if !terminal && repetitions[key] >= 5 {
			outcome = "1/2-1/2"
		}
		positions = append(positions, position{board: board, outcome: outcome})
	}
	add()
	for i, move := range record.Moves {
		board, err = board.PlayUCI(move.UCI)
		if err != nil {
			return nil, nil, fmt.Errorf("replay ply %d: %w", i+1, err)
		}
		moves = append(moves, move.UCI)
		add()
	}
	return positions, moves, nil
}

func cached(ctx context.Context, store Checkpoints, key Key, compute func() (Checkpoint, error)) (Checkpoint, error) {
	if store != nil {
		checkpoint, found, err := store.Load(ctx, key)
		if found || err != nil {
			return checkpoint, err
		}
	}
	checkpoint, err := compute()
	if err == nil && store != nil {
		err = store.Save(ctx, key, checkpoint)
	}
	return checkpoint, err
}

func (a *Analyzer) scan(ctx context.Context, initialFEN string, history []string, current position, name string) (Checkpoint, error) {
	if score, terminal := terminalScore(current, current.board.Side()); terminal {
		return Checkpoint{Score: score}, nil
	}
	result, err := a.search(ctx, name, engine.Request{
		InitialFEN: initialFEN, Moves: history, Depth: a.profile.ScanDepth,
	})
	if err != nil {
		return Checkpoint{}, err
	}
	lines := legalLines(current.board, result.Lines)
	if len(lines) == 0 || lines[0].Rank != 1 {
		return Checkpoint{}, errors.New("engine did not supply a legal primary line")
	}
	return Checkpoint{Score: lines[0].Score, BestMove: lines[0].Moves[0]}, nil
}

func (a *Analyzer) verify(ctx context.Context, initialFEN string, history []string, played string, root, child position, name string, interactive bool) (Checkpoint, error) {
	request := engine.Request{InitialFEN: initialFEN, Moves: history, Depth: a.profile.VerifyDepth, MultiPV: a.profile.MultiPV, Interactive: interactive}
	result, err := a.search(ctx, name, request)
	if err != nil {
		return Checkpoint{}, err
	}
	lines := verifiedLines(root.board, result.Lines)
	if len(lines) == 0 || lines[0].Rank != 1 {
		return Checkpoint{}, nil
	}
	checkpoint := Checkpoint{Better: lines}
	if interactive && lines[0].Moves[0] == played {
		checkpoint.Played = &lines[0]
		return checkpoint, nil
	}
	if exact, terminal := terminalScore(child, root.board.Side()); terminal {
		if exact.Mate != nil {
			one := 1
			exact.Mate = &one
		}
		checkpoint.Played = &engine.Line{Rank: 1, Depth: request.Depth, Score: exact, Moves: []string{played}}
		return checkpoint, nil
	}

	request.MultiPV, request.SearchMoves = 1, []string{played}
	result, err = a.search(ctx, name, request)
	if err != nil {
		return Checkpoint{}, err
	}
	playedLines := verifiedLines(root.board, result.Lines)
	if len(playedLines) > 0 && playedLines[0].Moves[0] == played {
		checkpoint.Played = &playedLines[0]
	}
	return checkpoint, nil
}

func (a *Analyzer) search(ctx context.Context, name string, request engine.Request) (engine.Result, error) {
	result, err := a.engine.Search(ctx, request)
	if err == nil && result.Name != name {
		err = fmt.Errorf("engine changed from %q to %q during analysis", name, result.Name)
	}
	return result, err
}

func legalLines(root game.Position, lines []engine.Line) []engine.Line {
	return linesFrom(root, lines, false)
}

func verifiedLines(root game.Position, lines []engine.Line) []engine.Line {
	return linesFrom(root, lines, true)
}

func linesFrom(root game.Position, lines []engine.Line, verifyMate bool) []engine.Line {
	valid := make([]engine.Line, 0, len(lines))
	for _, line := range lines {
		if len(line.Moves) == 0 {
			continue
		}
		board := root
		var err error
		for _, move := range line.Moves {
			board, err = board.PlayUCI(move)
			if err != nil {
				break
			}
		}
		if err == nil && (!verifyMate || provesMate(root, board, line)) {
			valid = append(valid, line)
		}
	}
	return valid
}

func provesMate(root, final game.Position, line engine.Line) bool {
	if line.Score.Mate == nil {
		return true
	}
	outcome, terminal := final.Terminal()
	if !terminal || outcome == "1/2-1/2" {
		return false
	}
	moverWon := (outcome == "1-0") == (root.Side() == "white")
	return moverWon == (*line.Score.Mate > 0)
}

func (a *Analyzer) moment(id, initialFEN, name string, moves []string, root position, ply int, verified Checkpoint) (Moment, bool) {
	if len(verified.Better) == 0 || len(verified.Better[0].Moves) == 0 ||
		verified.Played == nil || len(verified.Played.Moves) == 0 {
		return Moment{}, false
	}
	better, played := verified.Better[0], *verified.Played
	if better.Moves[0] == played.Moves[0] || !comparable(better, played) {
		return Moment{}, false
	}
	loss, mateChange := lossBetween(better.Score, played.Score)
	if !mateChange && loss < a.profile.LossThreshold {
		return Moment{}, false
	}
	evidence := a.evidence(id, initialFEN, name, moves, root, ply, played, verified.Better)
	return Moment{Ply: ply, Loss: loss, Evidence: evidence}, true
}

func (a *Analyzer) evidence(id, initialFEN, name string, moves []string, root position, ply int, played engine.Line, lines []engine.Line) Evidence {
	return Evidence{
		GameID: id, Ply: ply, InitialFEN: initialFEN, FEN: root.board.FEN(),
		History: slices.Clone(moves[:ply]), Side: root.board.Side(), Perspective: "mover",
		Engine: name, Profile: a.profile, Better: lines[0], Played: played,
		Alternatives: lines[1:], GameLine: slices.Clone(moves[ply:min(ply+3, len(moves))]),
	}
}

type candidate struct {
	ply        int
	loss       float64
	mateChange bool
}

func shortlist(positions []position, scores []engine.Score, player string, profile Profile) []candidate {
	choices := []candidate{}
	for ply := 0; ply+1 < len(positions); ply++ {
		if positions[ply].board.Side() != player {
			continue
		}
		loss, mate := lossBetween(scores[ply], reverse(scores[ply+1]))
		// Verify borderline positions since the initial pass uses a shallower search.
		if mate || loss >= profile.LossThreshold/2 {
			choices = append(choices, candidate{ply, loss, mate})
		}
	}
	slices.SortStableFunc(choices, func(first, second candidate) int {
		return comparePriority(first.mateChange, first.loss, second.mateChange, second.loss)
	})
	return choices[:min(len(choices), profile.CandidateLimit)]
}

func distinctMoments(moments []Moment) []Moment {
	slices.SortStableFunc(moments, func(first, second Moment) int {
		_, firstMate := lossBetween(first.Evidence.Better.Score, first.Evidence.Played.Score)
		_, secondMate := lossBetween(second.Evidence.Better.Score, second.Evidence.Played.Score)
		return comparePriority(firstMate, first.Loss, secondMate, second.Loss)
	})
	selected := make([]Moment, 0, min(maxMoments, len(moments)))
	for _, moment := range moments {
		consecutive := slices.ContainsFunc(selected, func(other Moment) bool {
			return sameContinuation(moment, other)
		})
		if consecutive {
			continue
		}
		selected = append(selected, moment)
		if len(selected) == maxMoments {
			break
		}
	}
	slices.SortFunc(selected, func(first, second Moment) int { return first.Ply - second.Ply })
	return selected
}

func sameContinuation(first, next Moment) bool {
	if first.Ply > next.Ply {
		first, next = next, first
	}
	offset := next.Ply - first.Ply
	played := first.Evidence.Played.Moves
	actual := first.Evidence.GameLine
	// Collapse a following move only if the same verified continuation
	// already shows that decision and the intervening play actually occurred.
	return offset == 2 && len(played) > offset && len(actual) > offset &&
		slices.Equal(played[:offset+1], actual[:offset+1])
}

func comparePriority(firstMate bool, firstLoss float64, secondMate bool, secondLoss float64) int {
	if firstMate != secondMate {
		if firstMate {
			return -1
		}
		return 1
	}
	if firstLoss > secondLoss {
		return -1
	}
	if firstLoss < secondLoss {
		return 1
	}
	return 0
}
