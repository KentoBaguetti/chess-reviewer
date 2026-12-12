package stockfish

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"

	"chesslab/internal/engine"
)

const drainTimeout = 500 * time.Millisecond

type process struct {
	cmd      *exec.Cmd
	in       io.WriteCloser
	lines    <-chan string
	stopScan context.CancelFunc
	scanDone <-chan struct{}
	output   io.ReadCloser
	name     string
	ratings  engine.RatingRange
	elo      int
}

func startProcess(lifetime, ctx context.Context, path string) (*process, error) {
	cmd := exec.CommandContext(lifetime, path)
	input, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		_ = input.Close()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		_ = input.Close()
		_ = output.Close()
		return nil, fmt.Errorf("start Stockfish at %q: %w", path, err)
	}

	lines := make(chan string, 32)
	scanCtx, stopScan := context.WithCancel(lifetime)
	scanDone := make(chan struct{})
	go func() {
		defer close(scanDone)
		scanLines(scanCtx, output, lines)
	}()
	session := &process{scanDone: scanDone, output: output, cmd: cmd, in: input, lines: lines, stopScan: stopScan, name: "Stockfish"}
	if err := session.handshake(ctx); err != nil {
		session.close()
		return nil, fmt.Errorf("initialize Stockfish: %w", err)
	}
	return session, nil
}

func scanLines(ctx context.Context, output io.Reader, lines chan<- string) {
	defer close(lines)
	scanner := bufio.NewScanner(output)
	scanner.Buffer(make([]byte, 4096), 256*1024)
	for scanner.Scan() {
		select {
		case lines <- scanner.Text():
		case <-ctx.Done():
			return
		}
	}
}

func (session *process) handshake(ctx context.Context) error {
	if err := session.send("uci"); err != nil {
		return err
	}
	if err := session.until(ctx, "uciok", func(line string) {
		if name, found := strings.CutPrefix(line, "id name "); found && name != "" {
			session.name = name
		}
		if fields := strings.Fields(line); len(fields) >= 5 && strings.HasPrefix(line, "option name UCI_Elo type spin") {
			for i, field := range fields[:len(fields)-1] {
				switch field {
				case "min":
					session.ratings.Min, _ = strconv.Atoi(fields[i+1])
				case "max":
					session.ratings.Max, _ = strconv.Atoi(fields[i+1])
				}
			}
		}
	}); err != nil {
		return err
	}

	if err := session.send("setoption name Threads value 1", "setoption name Hash value 32", "setoption name UCI_ShowWDL value true"); err != nil {
		return err
	}
	return session.ready(ctx)
}

func (session *process) ready(ctx context.Context) error {
	if err := session.send("isready"); err != nil {
		return err
	}
	return session.until(ctx, "readyok", nil)
}

func (session *process) until(ctx context.Context, target string, observe func(string)) error {
	for {
		line, err := session.receive(ctx)
		if err != nil {
			return err
		}
		if line == target {
			return nil
		}
		if observe != nil {
			observe(line)
		}
	}
}

func (session *process) send(commands ...string) error {
	for _, command := range commands {
		if _, err := io.WriteString(session.in, command+"\n"); err != nil {
			return fmt.Errorf("write Stockfish command: %w", err)
		}
	}
	return nil
}

func (session *process) receive(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	select {
	case line, open := <-session.lines:
		if !open {
			return "", errors.New("Stockfish closed its output")
		}
		if strings.HasPrefix(line, "info string CRITICAL ERROR") {
			return "", fmt.Errorf("Stockfish: %s", strings.TrimPrefix(line, "info string "))
		}
		return line, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func (session *process) close() {
	session.stopScan()
	_ = session.in.Close()
	_ = session.cmd.Process.Kill()
	// A descendant may still hold the write end. Unblock Scan before Wait
	// closes the command pipes.
	_ = session.output.Close()
	<-session.scanDone
	_ = session.cmd.Wait()
}

func (session *process) search(lifetime, ctx context.Context, request engine.Request) (engine.Result, bool, error) {
	if request.Elo > 0 && (session.ratings.Min <= 0 || request.Elo < session.ratings.Min || request.Elo > session.ratings.Max) {
		return engine.Result{}, true, errors.New("Stockfish does not support the requested rating")
	}
	if request.Elo != session.elo {
		if request.Elo == 0 {
			if err := session.send("setoption name UCI_LimitStrength value false"); err != nil {
				return engine.Result{}, false, err
			}
		} else if err := session.send("setoption name UCI_Elo value "+strconv.Itoa(request.Elo),
			"setoption name UCI_LimitStrength value true"); err != nil {
			return engine.Result{}, false, err
		}
		session.elo = request.Elo
	}
	multiPV := max(1, request.MultiPV)
	// Reset prior search state so root and restricted searches have comparable
	// budgets and a resumed position does not depend on earlier jobs.
	if err := session.send(
		"ucinewgame",
		"setoption name MultiPV value "+strconv.Itoa(multiPV),
	); err != nil {
		return engine.Result{}, false, err
	}
	if err := session.ready(ctx); err != nil {
		return engine.Result{}, false, err
	}

	position := "position startpos"
	if request.InitialFEN != "" {
		position = "position fen " + strings.Join(strings.Fields(request.InitialFEN), " ")
	}
	if len(request.Moves) != 0 {
		position += " moves " + strings.Join(request.Moves, " ")
	}
	limit := "go depth " + strconv.Itoa(request.Depth)
	if request.Nodes > 0 {
		limit = "go nodes " + strconv.Itoa(request.Nodes)
	}
	if len(request.SearchMoves) != 0 {
		limit += " searchmoves " + strings.Join(request.SearchMoves, " ")
	}
	if err := session.send(position, limit); err != nil {
		return engine.Result{}, false, err
	}

	candidates := make([]engine.Line, multiPV)
	for {
		line, err := session.receive(ctx)
		if err != nil {
			return engine.Result{}, ctx.Err() != nil && session.drain(lifetime), err
		}

		if best, found := strings.CutPrefix(line, "bestmove "); found {
			move, _, _ := strings.Cut(best, " ")
			// In limited-strength mode Stockfish may deliberately choose a
			// different move from the highest-scoring published line.
			if request.Elo > 0 && validMove(move) {
				return engine.Result{Name: session.name, BestMove: move}, true, nil
			}
			return collectResult(session.name, move, candidates, request.SearchMoves)
		}
		if candidate, ok := parseInfo(line); ok && candidate.Rank <= len(candidates) {
			previous := candidates[candidate.Rank-1]
			if candidate.Depth >= previous.Depth {
				candidates[candidate.Rank-1] = candidate
			}
		}
	}
}

// Stockfish emits exactly one bestmove per search. Draining it before sending
// any new position prevents late output from being credited to another caller.
func (session *process) drain(lifetime context.Context) bool {
	if lifetime.Err() != nil || session.send("stop") != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(lifetime, drainTimeout)
	defer cancel()
	for {
		line, err := session.receive(ctx)
		if err != nil {
			return false
		}
		if strings.HasPrefix(line, "bestmove ") {
			return true
		}
	}
}

func collectResult(name, move string, candidates []engine.Line, restricted []string) (engine.Result, bool, error) {
	result := engine.Result{Name: name}
	if move == "(none)" || move == "0000" {
		if len(restricted) != 0 {
			return engine.Result{}, true, errors.New("Stockfish found no legal restricted move")
		}
		return result, true, nil
	}
	if !validMove(move) || (len(restricted) != 0 && !slices.Contains(restricted, move)) {
		return engine.Result{}, false, errors.New("Stockfish returned an unexpected best move")
	}
	if len(candidates[0].Moves) == 0 || candidates[0].Moves[0] != move {
		return engine.Result{}, true, errors.New("Stockfish did not report a scored line for its best move")
	}
	result.BestMove = move
	depth := candidates[0].Depth
	for _, candidate := range candidates {
		if candidate.Depth == depth && len(candidate.Moves) > 0 {
			result.Lines = append(result.Lines, candidate)
		}
	}
	return result, true, nil
}

func parseInfo(line string) (engine.Line, bool) {
	tokens := strings.Fields(line)
	result := engine.Line{Rank: 1}
	if len(tokens) < 2 || tokens[0] != "info" || tokens[1] == "string" {
		return result, false
	}
	for i := 1; i < len(tokens); i++ {
		switch tokens[i] {
		case "multipv":
			if i+1 < len(tokens) {
				result.Rank, _ = strconv.Atoi(tokens[i+1])
				i++
			}
		case "depth":
			if i+1 < len(tokens) {
				result.Depth, _ = strconv.Atoi(tokens[i+1])
				i++
			}
		case "score":
			if i+2 < len(tokens) {
				setScore(&result.Score, tokens[i+1], tokens[i+2])
				i += 2
			}
		case "lowerbound":
			result.Score.Bound = engine.LowerBound
		case "upperbound":
			result.Score.Bound = engine.UpperBound
		case "wdl":
			if i+3 < len(tokens) {
				result.Score.WDL = parseWDL(tokens[i+1 : i+4])
				i += 3
			}
		case "pv":
			result.Moves = tokens[i+1:]
			return result, result.Rank > 0 && result.Depth > 0 && len(result.Moves) > 0 &&
				(result.Score.Centipawns != nil || result.Score.Mate != nil)
		case "string":
			return result, false
		}
	}
	return result, false
}

func setScore(score *engine.Score, unit, value string) {
	number, err := strconv.Atoi(value)
	if err != nil {
		return
	}
	switch unit {
	case "cp":
		score.Centipawns = &number
	case "mate":
		score.Mate = &number
	}
}

func parseWDL(tokens []string) *engine.WDL {
	counts := [3]int{}
	for i, token := range tokens {
		count, err := strconv.Atoi(token)
		if err != nil || count < 0 || count > 1000 {
			return nil
		}
		counts[i] = count
	}
	if counts[0]+counts[1]+counts[2] != 1000 {
		return nil
	}
	return &engine.WDL{Wins: counts[0], Draws: counts[1], Losses: counts[2]}
}
