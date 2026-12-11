# Chess Lab

Chess Lab is a local app for reviewing your chess games and turning key positions into practice. Your games and training history stay on your computer in SQLite.

## Features

- Import games from the public Chess.com archive or PGN and replay them move by move.
- Use Stockfish to find turning points, retry your moves, and compare continuations.
- Practice with sets drawn from recent games, scheduled reviews of saved positions, and multi-move drills with undo.
- Start a game against Stockfish from a replay or practice position, with difficulty based on your rating.
- Track Chess.com Rapid ratings, recurring themes, and first-try practice accuracy.
- Export a JSON backup and preview a restore in Settings.

## Requirements and configuration

- Go 1.24 or later, a C compiler, and SQLite development headers and libraries.
- Node.js 24 with npm, plus Make for the packaged build and `make test`.
- Internet access for Chess.com archive imports.

The defaults below work for a local setup without any environment variables.

| Variable | Default | Purpose |
| --- | --- | --- |
| `CHESSLAB_ADDR` | `127.0.0.1:8787` | Go service address. Must be on loopback. |
| `CHESSLAB_DATA_DIR` | `ChessLab` in your OS user configuration directory | Location of the SQLite database and restore recovery copies. |
| `CHESSLAB_STOCKFISH` | `stockfish` on `PATH` | Stockfish executable name or path. |
| `VITE_CHESSLAB_API` | `http://127.0.0.1:8787` | Frontend proxy target. Set this to the Go service URL if you change its address during development. |

If the macOS linker rejects the default SDK, set `SDKROOT` to an installed SDK compatible with your Command Line Tools when running Go or Make.

## Run locally

### Install Stockfish

On macOS with Homebrew, run `brew install stockfish`. On other platforms, install Stockfish and add it to `PATH` or set `CHESSLAB_STOCKFISH`. Stockfish powers analysis, drills, and engine play. PGN import and replay also work without it.

### Build and run

```sh
make build
./bin/chesslab
```

Open [http://127.0.0.1:8787](http://127.0.0.1:8787). The executable includes the frontend.

### Develop with Vite

Run `go run ./cmd/chesslab` in one terminal. In a second terminal, run `npm ci --prefix web` followed by `npm run dev --prefix web`, then open the URL printed by Vite.

## Checks

After installing frontend dependencies with `npm ci --prefix web`, run `make test` for Go race tests, frontend unit tests, and TypeScript checks. Run `npm run build --prefix web` to check the production frontend build.

- With Chrome installed, run `npm run test:browser --prefix web` to exercise the frontend against API fixtures without starting the Go service.
- With Stockfish installed, run `CHESSLAB_STOCKFISH=stockfish go test -race ./... -run '^TestNativeStockfish'` to check the native engine. Substitute the executable path if it is outside `PATH`.

See the [API contract](api/openapi.yaml) for endpoint and fixture definitions.
