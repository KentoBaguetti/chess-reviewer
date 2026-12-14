# Chess Lab

Chess Lab is a local chess study app. Review your games with Stockfish, spot recurring mistakes, and turn them into a daily practice plan. Your games and training history stay on your computer in SQLite.

## Features

- Import games from Chess.com or PGN and replay them move by move.
- Retry key positions, compare engine lines, and label missed tactics.
- Practice recurring weaknesses with daily drills and scheduled reviews.
- Learn openings and rehearse lines you missed in your own games.
- Play against Stockfish from a replay or practice position.
- Track Rapid ratings and practice accuracy, and back up your data in Settings.

## Requirements

- Go 1.24 or later, Make, a C compiler, and SQLite development headers and libraries.
- Node.js 24 with npm.
- Stockfish for analysis, drills, and engine play. PGN import and replay work without it.

On macOS, install the Xcode Command Line Tools with `xcode-select --install` if needed. Then use Homebrew for the remaining dependencies.

```sh
brew install go node@24 stockfish
export PATH="$(brew --prefix node@24)/bin:$PATH"
```

On other platforms, install the dependencies with your package manager. If Stockfish is outside your `PATH`, set `CHESSLAB_STOCKFISH` to its executable path.

## Install and launch

```sh
git clone https://github.com/KentoBaguetti/chess-reviewer.git
cd chess-reviewer
./run.sh
```

Open [http://127.0.0.1:8787](http://127.0.0.1:8787). Press Ctrl+C to stop the server. Launch it again with `./bin/chesslab`.

The launcher builds the app before starting it. To build and launch manually, run `make build` followed by `./bin/chesslab`. The first build and Chess.com imports require internet access.

## Documentation

- [Game review and board controls](docs/game-review.md)
- [Themes, weaknesses, and daily practice](docs/practice.md)
- [Opening training and mastery](docs/opening-training.md)
- [App design and data storage](docs/architecture.md)
- [Configuration, development, and tests](docs/development.md)
