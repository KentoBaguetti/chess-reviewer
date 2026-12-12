// Package stockfish runs a single native Stockfish process behind a bounded UCI queue.
package stockfish

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"chesslab/internal/engine"
)

var (
	ErrClosed = errors.New("Stockfish worker is closed")
	ErrBusy   = errors.New("Stockfish queue is full")
)

const (
	maxQueue         = 128
	interactiveBurst = 4
	commandTimeout   = 20 * time.Second
)

// Worker owns the process and serializes all UCI commands. Interactive searches
// take priority between positions while queued background searches keep making progress.
type Worker struct {
	path   string
	ctx    context.Context
	cancel context.CancelFunc
	done   chan struct{}
	wakeup chan struct{}

	mu          sync.Mutex
	current     *process // only immutable handshake fields and scanDone are shared
	interactive []*call
	background  []*call
}

type call struct {
	ctx     context.Context
	request *engine.Request
	reply   chan response
}

type response struct {
	result engine.Result
	err    error
}

func New(path string) *Worker {
	if path == "" {
		path = "stockfish"
	}
	ctx, cancel := context.WithCancel(context.Background())
	worker := &Worker{
		path: path, ctx: ctx, cancel: cancel,
		done: make(chan struct{}), wakeup: make(chan struct{}, 1),
	}
	go worker.run()
	return worker
}

func (worker *Worker) Probe(ctx context.Context) (string, error) {
	result, err := worker.submit(ctx, nil)
	return result.Name, err
}

func (worker *Worker) RatingRange(ctx context.Context) (engine.RatingRange, error) {
	result, err := worker.submit(ctx, nil)
	return result.RatingRange, err
}

func (worker *Worker) Search(ctx context.Context, request engine.Request) (engine.Result, error) {
	if err := validateRequest(request); err != nil {
		return engine.Result{}, err
	}

	// The caller may reuse its input while a cancelled search is still draining.
	request.Moves = append([]string(nil), request.Moves...)
	request.SearchMoves = append([]string(nil), request.SearchMoves...)
	return worker.submit(ctx, &request)
}

func (worker *Worker) Close() error {
	worker.cancel()
	<-worker.done
	return nil
}

func (worker *Worker) submit(ctx context.Context, request *engine.Request) (engine.Result, error) {
	if err := ctx.Err(); err != nil {
		return engine.Result{}, err
	}
	waiting := &call{ctx: ctx, request: request, reply: make(chan response, 1)}
	if err := worker.enqueue(waiting); err != nil {
		return engine.Result{}, err
	}

	select {
	case result := <-waiting.reply:
		if err := ctx.Err(); err != nil {
			return engine.Result{}, err
		}
		return result.result, result.err
	case <-ctx.Done():
		return engine.Result{}, ctx.Err()
	case <-worker.ctx.Done():
		return engine.Result{}, ErrClosed
	}
}

func (worker *Worker) enqueue(waiting *call) error {
	worker.mu.Lock()
	defer worker.mu.Unlock()

	if worker.ctx.Err() != nil {
		return ErrClosed
	}
	if waiting.request == nil && worker.current != nil {
		select {
		case <-worker.current.scanDone:
		default:
			waiting.reply <- metadata(worker.current)
			return nil
		}
	}
	if len(worker.background)+len(worker.interactive) == maxQueue {
		worker.background = discardCancelled(worker.background)
		worker.interactive = discardCancelled(worker.interactive)
		if len(worker.background)+len(worker.interactive) == maxQueue {
			return ErrBusy
		}
	}
	if waiting.request == nil || waiting.request.Interactive {
		worker.interactive = append(worker.interactive, waiting)
	} else {
		worker.background = append(worker.background, waiting)
	}
	select {
	case worker.wakeup <- struct{}{}:
	default:
	}
	return nil
}

func discardCancelled(queue []*call) []*call {
	remaining := queue[:0]
	for _, waiting := range queue {
		if waiting.ctx.Err() == nil {
			remaining = append(remaining, waiting)
		}
	}
	clear(queue[len(remaining):])
	return remaining
}

func (worker *Worker) nextCall(burst *int) *call {
	worker.mu.Lock()
	defer worker.mu.Unlock()

	if len(worker.interactive) > 0 && (*burst < interactiveBurst || len(worker.background) == 0) {
		*burst = min(*burst+1, interactiveBurst)
		return pop(&worker.interactive)
	}
	if len(worker.background) > 0 {
		*burst = 0
		return pop(&worker.background)
	}
	return nil
}

func pop(queue *[]*call) *call {
	first := (*queue)[0]
	(*queue)[0] = nil
	*queue = (*queue)[1:]
	return first
}

func (worker *Worker) run() {
	defer close(worker.done)
	var process *process
	defer func() {
		if process != nil {
			process.close()
		}
		worker.mu.Lock()
		worker.current = nil
		worker.background = nil
		worker.interactive = nil
		worker.mu.Unlock()
	}()

	burst := 0
	for worker.ctx.Err() == nil {
		waiting := worker.nextCall(&burst)
		if waiting == nil {
			select {
			case <-worker.wakeup:
				continue
			case <-worker.ctx.Done():
				return
			}
		}
		if waiting.ctx.Err() != nil {
			continue
		}

		if process != nil {
			select {
			case <-process.scanDone:
				process.close()
				process = nil
			default:
			}
		}
		result, healthy, err := worker.execute(&process, waiting)
		if !healthy && process != nil {
			worker.mu.Lock()
			worker.current = nil
			worker.mu.Unlock()
			process.close()
			process = nil
		}
		waiting.reply <- response{result: result, err: err}
	}
}

func metadata(p *process) response {
	return response{result: engine.Result{Name: p.name, RatingRange: p.ratings}}
}

// Probes submitted during the handshake must not wait for the first search.
func (worker *Worker) publish(p *process) {
	worker.mu.Lock()
	defer worker.mu.Unlock()
	worker.current = p
	keep := worker.interactive[:0]
	for _, waiting := range worker.interactive {
		if waiting.request == nil {
			waiting.reply <- metadata(p)
		} else {
			keep = append(keep, waiting)
		}
	}
	clear(worker.interactive[len(keep):])
	worker.interactive = keep
}

func (worker *Worker) execute(process **process, waiting *call) (engine.Result, bool, error) {
	ctx, cancel := context.WithTimeout(waiting.ctx, commandTimeout)
	defer cancel()
	interrupt := context.AfterFunc(worker.ctx, cancel)
	defer interrupt()

	if *process == nil {
		started, err := startProcess(worker.ctx, ctx, worker.path)
		if err != nil {
			return engine.Result{}, false, err
		}
		*process = started
		worker.publish(started)
	}
	if waiting.request == nil {
		return metadata(*process).result, true, nil
	}
	return (*process).search(worker.ctx, ctx, *waiting.request)
}

func validateRequest(request engine.Request) error {
	if request.Elo < 0 || (request.Elo != 0 && (request.MultiPV > 1 || len(request.SearchMoves) != 0)) {
		return errors.New("a rated Stockfish search requires one unrestricted line")
	}
	if request.Depth < 0 || request.Nodes < 0 || (request.Depth == 0) == (request.Nodes == 0) {
		return errors.New("set exactly one positive Stockfish depth or node limit")
	}
	if request.MultiPV < 0 || request.MultiPV > 32 {
		return errors.New("Stockfish MultiPV must be between 0 and 32")
	}
	if len(request.InitialFEN) > 128 || strings.ContainsAny(request.InitialFEN, "\r\n\x00") {
		return errors.New("invalid Stockfish starting FEN")
	}
	if fen := strings.Fields(request.InitialFEN); request.InitialFEN != "" && len(fen) != 6 {
		return errors.New("Stockfish starting FEN must have six fields")
	}
	for _, move := range request.Moves {
		if !validMove(move) {
			return errors.New("invalid move in Stockfish position history")
		}
	}
	for _, move := range request.SearchMoves {
		if !validMove(move) {
			return errors.New("invalid restricted Stockfish move")
		}
	}
	return nil
}

func validMove(move string) bool {
	if len(move) != 4 && len(move) != 5 {
		return false
	}
	if move[0] < 'a' || move[0] > 'h' || move[2] < 'a' || move[2] > 'h' ||
		move[1] < '1' || move[1] > '8' || move[3] < '1' || move[3] > '8' {
		return false
	}
	return len(move) == 4 || strings.ContainsRune("qrbn", rune(move[4]))
}
