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
./run.sh
```

Stop any previous Chess Lab server with Ctrl+C first. The script runs `make build` and launches the executable only if the build succeeds. On macOS it uses the Command Line Tools 26.5 SDK when installed, unless you set `SDKROOT` or `DEVELOPER_DIR`. Otherwise it uses your configured toolchain. These settings apply only to this launch.

Open [http://127.0.0.1:8787](http://127.0.0.1:8787). The executable includes the frontend.

### Develop with Vite

Run `go run ./cmd/chesslab` in one terminal. In a second terminal, run `npm ci --prefix web` followed by `npm run dev --prefix web`, then open the URL printed by Vite.

## Checks

After installing frontend dependencies with `npm ci --prefix web`, run `make test` for Go race tests, frontend unit tests, and TypeScript checks. Run `npm run build --prefix web` to check the production frontend build.

- With Chrome installed, run `npm run test:browser --prefix web` to exercise the frontend against API fixtures without starting the Go service.
- With Stockfish installed, run `CHESSLAB_STOCKFISH=stockfish go test -race ./... -run '^TestNativeStockfish'` to check the native engine. Substitute the executable path if it is outside `PATH`.

See the [API contract](api/openapi.yaml) for endpoint and fixture definitions.

## Board controls

Click or drag a piece to see legal moves. Dots show open destinations and rings show captures. Scheduled practice hides these hints until you enter a retry. Replay and guided opening lessons show all legal moves. Opening recall, random opponents and daily opening reviews hide the markers.

Right-click a square to mark it red or drag with the right button to draw an orange arrow. Repeat the same gesture to remove one mark. Left-click the board or press Escape to clear them all. Marks follow the board when you flip it and clear when the position changes.

## Opening practice

Open **Learning → Openings** and choose the London System, Queen’s Gambit, Caro-Kann or Sicilian. Start with **Learn** for explanations, then use **Recall** to play from memory. **Explore** lets you follow branches and practice from a specific position. **Random opponent** varies the replies across your enabled lines.

**Start training** builds a daily set of up to 12 positions from scheduled reviews, your games and new lines. Choose a priority for each opening and uncheck any lines you want to skip. Progress is saved locally and included in backups.

When you play outside a line, Stockfish evaluates the move. Choose **Play this move out** to test your idea in a game. See [Opening training](docs/opening-training.md) for the review schedule, mastery calculation and game selection.

## Automatic themes and daily practice

After a move or reveal, feedback classifies the original game decision. Chess Lab compares the two stored Stockfish lines locally, including for previously analyzed games. Expected score is win probability plus half the draw probability. A drop of 15 percentage points marks a mistake and 30 marks a blunder. Smaller retained losses are inaccuracies. Allowing forced mate also counts as a blunder. Missing a forced mate or a detected material opportunity can count as a miss at any severity.

The tactical rules inspect up to six half-moves for captures, material loss, exchanges, forks, absolute pins, skewers, discovered attacks and back-rank mates. These are suggestions. Short lines can miss compensation or longer combinations. Confirm a suggested theme in review or save your own to override the automatic labels. The Rapid report still uses confirmed themes from completed reviews.

**Progress → Weakness profile** compares the latest 20 analyzed games across time controls with the previous 20. Each game contributes up to five verified turning points. Skipped positions and those marked unhelpful are excluded. A game counts once per theme. Misses and blunders count positions and can overlap across themes. Themes present in at least two games rank first. Within each group, the score combines recency-weighted game counts, total expected score lost and a smoothed penalty for failed scheduled first tries.

**Learning → Practice → Today’s plan** supplements due reviews with up to eight distinct positions. Four slots target the top theme, two target the second, and remaining slots use a mix. Older or unpracticed positions come first, then fewer scheduled attempts and larger losses. Due positions and positions already graded on schedule today stay separate. Extra attempts, including reveals, count toward matching daily positions without changing scheduled accuracy. Skips and ungraded attempts leave positions available. The plan uses the configured practice timezone and refreshes when reopened.
