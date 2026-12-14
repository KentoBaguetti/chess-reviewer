# App design and data storage

Chess Lab runs on your computer. The Go executable serves the React and TypeScript interface and the [HTTP API](../api/openapi.yaml) on a loopback address. The packaged app needs no separate frontend server. Stockfish runs as a local process and SQLite stores your games and progress.

## From game to practice plan

1. **Import.** The app reads a PGN or fetches games from the public Chess.com archive. It records the moves so you can replay games without running Stockfish.
2. **Analyze.** A background job scans the game and checks promising turning points more deeply. The engine adapter communicates with Stockfish through the Universal Chess Interface (UCI). Saved analysis lets the app reuse lines during review.
3. **Review.** The interface withholds the answer until you attempt a position or reveal it. Local rules compare the continuations and suggest tactical themes. You can correct the labels before finishing the review.
4. **Plan.** The weakness profile groups themes across games. The daily planner uses those rankings to select extra positions while the training schedule tracks when saved positions are due.

## Where the code lives

| Area | Source |
| --- | --- |
| Browser interface and opening repertoire | [web/src](../web/src) |
| Startup and embedded frontend | [cmd/chesslab](../cmd/chesslab) |
| HTTP handlers and workflows | [api](../internal/api), [workflow](../internal/workflow) |
| Background work and persistence | [jobs](../internal/jobs), [storage](../internal/storage) |
| Chess rules and imports | [game](../internal/game), [importer](../internal/importer) |
| Stockfish and move evaluation | [engine](../internal/engine), [analysis](../internal/analysis) |
| Tactical labels and recurring themes | [classification](../internal/classification), [weaknesses](../internal/weaknesses) |
| Daily plans and review intervals | [planner](../internal/planner), [training](../internal/training) |

## Data and backups

By default, Chess Lab stores `chesslab.sqlite3` in the `ChessLab` folder under your operating system’s user configuration directory. To change the location, set [CHESSLAB_DATA_DIR](development.md) before launching.

In **Settings**, select **Download backup** to export a JSON file. To restore it, select **Choose backup** and check the preview. **Restore backup** replaces your current data. Chess Lab saves a recovery copy under `restore-recovery/` in the data directory before replacing it.
