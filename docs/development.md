# Development and configuration

## Build and launch

From the repository root, run `./run.sh`. The script stops if the build fails. To run the same build and start the server manually, use

```sh
make build
./bin/chesslab
```

The build installs npm dependencies from the lockfile, checks TypeScript, builds the frontend with Vite and embeds it in the Go executable. Rebuild after changing the source. You can run the existing executable directly between builds.

If port 8787 is busy, stop the previous server with Ctrl+C or choose another loopback address with `CHESSLAB_ADDR=127.0.0.1:8788 ./run.sh`. Open the corresponding address in your browser.

On macOS, `run.sh` selects the Command Line Tools 26.5 SDK for this launch if installed and both `SDKROOT` and `DEVELOPER_DIR` are unset. If the linker rejects your default SDK during a manual build, set `SDKROOT` to a compatible installed SDK.

## Configuration

The default configuration works without setting any environment variables.

| Variable | Default | Purpose |
| --- | --- | --- |
| `CHESSLAB_ADDR` | `127.0.0.1:8787` | Go service address. Must be on loopback. |
| `CHESSLAB_DATA_DIR` | `ChessLab` in your OS user configuration directory | Location of the SQLite database and restore recovery copies. |
| `CHESSLAB_STOCKFISH` | `stockfish` on `PATH` | Stockfish executable name or path. |
| `VITE_CHESSLAB_API` | `http://127.0.0.1:8787` | Frontend proxy target. Set this to the Go service URL if you change its address during development. |

## Develop with Vite

Run `go run ./cmd/chesslab` in one terminal. In a second terminal, run `npm ci --prefix web` followed by `npm run dev --prefix web`, then open the URL printed by Vite.

## Checks

After installing frontend dependencies with `npm ci --prefix web`, run `make test` for Go race tests, frontend unit tests, and TypeScript checks. Run `npm run build --prefix web` to check the production frontend build.

- With Chrome installed, run `npm run test:browser --prefix web` to exercise the frontend against API fixtures without starting the Go service.
- With Stockfish installed, run `CHESSLAB_STOCKFISH=stockfish go test -race ./... -run '^TestNativeStockfish'` to check the native engine. Substitute the executable path if it is outside `PATH`.

See the [API contract](../api/openapi.yaml) for endpoint and fixture definitions.
