# Chess Lab backend

Chess Lab runs a single local Go service. It serves the packaged React app and the `/api/v1` API, stores application data in one SQLite database, and starts a local Stockfish subprocess when an engine operation needs it.

## Runtime diagram

Arrows show which component calls another component or accesses storage. HTTP responses and search results return along the same connections.

```mermaid
flowchart TD
    Browser["React app in the browser"]

    subgraph Backend["Local Go process · cmd/chesslab"]
        Server["Loopback HTTP server<br/>Embedded frontend and API dispatch"]
        API["API router · internal/api<br/>Games, PGN import, settings, job status"]
        Workflow["Feature handlers · internal/workflow<br/>Review, practice, drills, rated play,<br/>Rapid progress, backup and restore"]
        Jobs["Job manager · internal/jobs<br/>Persistent queue, progress, cancellation"]
        Importer["Archive importer<br/>internal/importer/chesscom"]
        Runner["Game-analysis runner<br/>workflow.AnalysisJobs"]
        Analyzer["Analyzer · internal/analysis<br/>Evaluation, grading, drill replies"]
        Worker["Stockfish worker · internal/engine/stockfish<br/>Interactive and background search queues"]
        Stores["Shared SQLite connection · database/sql + cgo<br/>Game and settings store · workflow store"]

        Server -->|"/api/v1"| API
        API -->|"Dispatch registered feature routes"| Workflow
        API -->|"Read and write games and settings"| Stores
        API -->|"Queue imports, list or cancel jobs"| Jobs
        Workflow -->|"Queue analysis, pause jobs for restore"| Jobs
        Jobs -->|"Run import"| Importer
        Jobs -->|"Run game analysis"| Runner
        Jobs -->|"Persist job state"| Stores
        Importer -->|"Save imported games"| Stores
        Runner -->|"Read games, save checkpoints and results"| Stores
        Runner -->|"Evaluate games"| Analyzer
        Workflow -->|"Read and write feature data"| Stores
        Workflow -->|"Grade moves and evaluate drill turns"| Analyzer
        Analyzer -->|"Search through engine interface"| Worker
        Workflow -->|"Get rated engine moves"| Worker
    end

    Browser -->|"Local HTTP"| Server
    Importer -->|"HTTPS archive requests"| ChessCom["Chess.com public API"]
    Worker -->|"UCI over stdin and stdout"| Stockfish["Local Stockfish subprocess"]
    Stores --> Database[("chesslab.sqlite3")]
    Workflow -->|"Write snapshot before restore"| Recovery["restore-recovery/ JSON files"]
```

## Shared Go packages

| Package | How it connects |
| --- | --- |
| [`game`](../internal/game/) | The API and archive importer use it to parse PGN. Analysis, coaching, and rated play use its position model, chess rules, and move notation. |
| [`analysis`](../internal/analysis/) | The game-analysis runner uses it to score games and select moments. Feature handlers use it to grade moves and evaluate drill turns. |
| [`engine`](../internal/engine/) | Defines the search interface and result types shared by analysis and the Stockfish worker. Rated play also uses the engine request and result types. |
| [`coaching`](../internal/coaching/) | Feature handlers turn verified analysis evidence into feedback using local templates. |
| [`training`](../internal/training/) | The workflow store uses calendar rules to calculate the next due date when it records a scheduled attempt. |
| [`progress`](../internal/progress/) | The workflow store supplies game, review, and attempt data to build the Rapid progress report. |

## How requests move through it

- **Import.** PGN import parses and saves the game during the HTTP request. Chess.com import queues a job and returns a job ID. The importer fetches public archives in the background and writes games to the same database.
- **Analyze.** An analysis job reads a saved game and uses Stockfish to scan it and verify turning points. The runner saves checkpoints as it goes, then stores the evaluation graph and review moments for the UI.
- **Practice and play.** Feature handlers read saved analysis to serve blind prompts and build practice sets. Move grading, drill replies, and rated play can request interactive searches through the shared Stockfish worker. The workflow store records attempts and due dates together when a scheduled attempt is completed.
- **Backup and restore.** The API exports a JSON snapshot. Restore takes an exclusive lock on HTTP mutations, pauses background jobs, writes a recovery snapshot, and replaces the database contents in a transaction.

See [server startup](../cmd/chesslab/main.go), [feature route registration](../internal/workflow/http.go), and the [API contract](../api/openapi.yaml).
