# Chess Lab

Review completed Chess.com games, retry the decisions that mattered, and practice saved positions from your games. Chess Lab runs on one computer. The React app talks to a Go service on loopback, and the Go service keeps your games and practice history in SQLite.

The product and build plans live in the Obsidian vault under `second-brain/projects/chess-lab`. See [TASKS.md](TASKS.md) for implementation status and [the API contract](api/openapi.yaml) for endpoint and fixture definitions.

## Install Stockfish

On macOS, install Stockfish with Homebrew before starting Chess Lab so game analysis and engine-powered training are available.

```sh
brew install stockfish
```

Chess Lab looks for `stockfish` on your `PATH` by default. If you installed it elsewhere, set `CHESSLAB_STOCKFISH` to the executable path. PGN import and replay can run without Stockfish.

## Development

Use Go 1.24 or later with a C compiler and SQLite development libraries, and Node.js 24 with npm.

```sh
go run ./cmd/chesslab
npm ci --prefix web
npm run dev --prefix web
```

Run the Go service and Vite in separate terminals. Vite proxies relative `/api/v1` requests to `http://127.0.0.1:8787`. The API listens on loopback. Chess.com username imports need internet access.

On a Mac with multiple SDKs, use the Command Line Tools installation if the default linker rejects the SQLite SDK. Prefix the Go or Make command with `DEVELOPER_DIR=/Library/Developer/CommandLineTools`.

| Environment variable | Default |
| --- | --- |
| `CHESSLAB_ADDR` | `127.0.0.1:8787` |
| `CHESSLAB_DATA_DIR` | A Chess Lab directory in the current user's application data location |
| `CHESSLAB_STOCKFISH` | A `stockfish` executable on `PATH` |

Keep personal PGNs and data directories outside version control. The fixtures in `api/fixtures/` use fictional names and sample positions.

## Package and run locally

```sh
make build
./bin/chesslab
```

Open `http://127.0.0.1:8787` and stop the service with Ctrl+C. The executable includes the built frontend.

Settings can export a versioned JSON backup and preview a restore. A restore replaces the active profile. Chess Lab writes a recovery copy into `restore-recovery/` inside the data directory before applying it.

## Personal pilot

Import your latest ten rated Chess.com Rapid games, complete each review, and choose one recurring theme in Progress. Mark whether each of the first twenty surfaced moments was useful and note any misleading explanation or grade. Record the time from import to your first retry.

Practice for about ten minutes on playing days and review the next ten comparable games with the same analysis settings. Compare the chosen theme's game counts and review coverage across the two windows. The rating graph provides longer-term context.

## Checks

```sh
go test ./...
go test -race ./...
npm test --prefix web
npm run build --prefix web
```

To verify the engine adapter against your installed Stockfish, set its path for the native check.

```sh
CHESSLAB_STOCKFISH=/path/to/stockfish go test -race ./internal/engine/stockfish -run TestNativeStockfish
```

With Chrome installed, run `npm run test:browser --prefix web` to check replay, scheduled practice, and restore against intercepted API fixtures. The browser suite does not require a running Go service.
