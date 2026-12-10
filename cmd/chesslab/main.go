package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"chesslab/internal/api"
	"chesslab/internal/engine/stockfish"
	"chesslab/internal/importer/chesscom"
	"chesslab/internal/jobs"
	"chesslab/internal/storage/sqlite"
	"chesslab/internal/workflow"
)

const version = "0.1.0"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		slog.Error("Chess Lab stopped", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	addr := envOrDefault("CHESSLAB_ADDR", "127.0.0.1:8787")
	host, _, err := net.SplitHostPort(addr)
	if err != nil || !api.IsLoopbackHost(host) {
		return fmt.Errorf("CHESSLAB_ADDR must be a loopback address with a port")
	}
	directory := os.Getenv("CHESSLAB_DATA_DIR")
	if directory == "" {
		config, err := os.UserConfigDir()
		if err != nil {
			return fmt.Errorf("find local configuration directory: %w", err)
		}
		directory = filepath.Join(config, "ChessLab")
	}
	store, err := sqlite.Open(ctx, directory)
	if err != nil {
		return err
	}
	defer store.Close()

	engineCommand := envOrDefault("CHESSLAB_STOCKFISH", "stockfish")
	enginePath, err := exec.LookPath(engineCommand)
	engineAvailable := err == nil
	if !engineAvailable {
		enginePath = engineCommand
		if os.Getenv("CHESSLAB_STOCKFISH") != "" {
			slog.Warn("Stockfish executable unavailable", "error", err)
		}
	}
	engine := stockfish.New(enginePath)
	defer engine.Close()

	training := workflow.NewStore(store.DB(), nil)
	if err := training.Migrate(ctx, store.Migrate); err != nil {
		return err
	}
	manager := jobs.NewManager(store.DB())
	router := api.New(store, manager, api.Config{Version: version, EngineAvailable: engineAvailable})
	chessCom, err := chesscom.New(nil, "", store)
	if err != nil {
		return err
	}
	router.RegisterChessCom(chessCom)
	analysisJobs := workflow.NewAnalysisJobs(training, store, engine)
	manager.Register("analysis", analysisJobs.Run)
	features := workflow.NewHTTP(training, store, manager, analysisJobs)
	features.Register(router.Mux)
	if err := manager.Start(ctx); err != nil {
		return fmt.Errorf("start job manager: %w", err)
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := manager.Close(closeCtx); err != nil {
			slog.Warn("stop job manager", "error", err)
		}
	}()

	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen locally: %w", err)
	}
	server := &http.Server{
		Handler:           webHandler(features.Handler(router)),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      45 * time.Second,
		IdleTimeout:       time.Minute,
	}
	slog.Info("Chess Lab running", "address", listener.Addr(), "data", directory)
	served := make(chan error, 1)
	go func() { served <- server.Serve(listener) }()
	select {
	case err := <-served:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			_ = server.Close()
			return fmt.Errorf("shut down server gracefully: %w", err)
		}
		return nil
	}
}

func envOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
