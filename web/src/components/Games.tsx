import { useRef, useState } from "react";
import type { FormEvent } from "react";
import { api } from "../api";
import { formatTimeControl, initialFen } from "../chess";
import type { Color, GameSummary } from "../models";
import { Link, navigate } from "../navigation";
import { useResource } from "../resources";
import { ArchiveImport } from "./ArchiveImport";
import { Board } from "./Board";
import { EmptyState, ErrorNotice, LoadState } from "./States";

const dateFormat = new Intl.DateTimeFormat(undefined, { dateStyle: "medium" });

function gameDate(value: string | null) {
  return value ? dateFormat.format(new Date(value)) : "Date unavailable";
}

export function Games() {
  const [offset, setOffset] = useState(0);
  const games = useResource((signal) => api.games(offset, signal), offset);
  const hasGames = (games.value?.items.length ?? 0) > 0;

  return (
    <>
      <div className="page-heading">
        <h1>Games</h1>
        <p>Import a finished game and replay it move by move.</p>
      </div>
      <div className={`library ${hasGames ? "library-filled" : ""}`}>
        <div className="library-main">
          <ArchiveImport onImported={games.reload} />
          <details className="pgn-fallback" open={!hasGames || undefined}>
            <summary>Import a PGN instead</summary>
            <PGNImport />
          </details>
          <section className="saved-games" aria-labelledby="saved-heading">
            <header className="section-heading">
              <h2 id="saved-heading">Game library</h2>
              {games.value && <span>{games.value.total} {games.value.total === 1 ? "game" : "games"}</span>}
            </header>
            <LoadState resource={games}>{({ items, total, limit }) =>
              items.length === 0 ? <EmptyState title="No saved games"><p>Imported games will appear here.</p></EmptyState>
                : <>
                  <ul className="game-list">{items.map((game) => <GameRow key={game.id} game={game} />)}</ul>
                  {(offset > 0 || total > limit) && <div className="pagination">
                    <button type="button" className="secondary" disabled={offset === 0 || games.loading}
                      onClick={() => setOffset(Math.max(0, offset - limit))}>Previous</button>
                    <span>{offset + 1}–{Math.min(total, offset + limit)} of {total}</span>
                    <button type="button" className="secondary" disabled={offset + limit >= total || games.loading}
                      onClick={() => setOffset(offset + limit)}>Next</button>
                  </div>}
                </>
            }</LoadState>
          </section>
        </div>
        <aside className="library-preview" aria-label="Starting position preview">
          <Board fen={initialFen} orientation="white" />
          <p>Starting position</p>
        </aside>
      </div>
    </>
  );
}

function GameRow({ game }: { game: GameSummary }) {
  return <li>
    <Link className="game-row" href={`/games/${encodeURIComponent(game.id)}`}>
      <span className="game-colors" aria-hidden="true"><i /><i /></span>
      <span className="game-row-title">
        <strong>{game.white || "White"} <span>vs.</span> {game.black || "Black"}</strong>
        <small>{[gameDate(game.playedAt), game.timeClass, formatTimeControl(game.timeControl)].filter(Boolean).join(" · ")}</small>
      </span>
      <span className="game-result">{game.result}</span>
      <span className="row-arrow" aria-hidden="true">›</span>
    </Link>
  </li>;
}

function PGNImport() {
  const [pgn, setPGN] = useState("");
  const [color, setColor] = useState<Color | "">("");
  const [error, setError] = useState<unknown>();
  const [pending, setPending] = useState(false);
  const fileInput = useRef<HTMLInputElement>(null);

  async function importGame(event: FormEvent) {
    event.preventDefault();
    if (pending || !pgn.trim()) return;
    setError(undefined);
    setPending(true);
    try {
      const { gameId, existing } = await api.importPGN(pgn.trim(), color || undefined);
      navigate(`/games/${encodeURIComponent(gameId)}${existing ? "?existing=1" : ""}`);
    } catch (problem) {
      setError(problem);
    } finally {
      setPending(false);
    }
  }

  async function readFile(file?: File) {
    if (!file) return;
    try {
      setError(undefined);
      if (file.size > 2 * 1024 * 1024) throw new Error("Choose a PGN file smaller than 2 MB.");
      setPGN(await file.text());
    } catch (problem) {
      setError(problem);
    }
  }

  return <form className="import-form" onSubmit={importGame}>
    <h2>Import a PGN</h2>
    <div className="import-input">
      <label htmlFor="pgn-text">Game notation</label>
      <textarea id="pgn-text" rows={5} value={pgn} disabled={pending} spellCheck={false}
        onChange={(event) => setPGN(event.target.value)}
        placeholder={'[White "Player 1"]\n[Black "Player 2"]\n\n1. e4 e5 …'} />
    </div>
    <div className="import-actions">
      <label className="player-select">I played
        <select aria-label="Player color" value={color} disabled={pending} onChange={(event) => setColor(event.target.value as Color | "")}>
          <option value="">Choose later</option>
          <option value="white">White</option>
          <option value="black">Black</option>
        </select>
      </label>
      <input ref={fileInput} type="file" accept=".pgn,.txt,application/x-chess-pgn,text/plain" hidden
        onChange={(event) => {
          void readFile(event.target.files?.[0]);
          event.target.value = "";
        }} />
      <div className="action-row">
        <button type="button" className="secondary" disabled={pending} onClick={() => fileInput.current?.click()}>Choose file</button>
        <button type="submit" className="primary" disabled={pending || !pgn.trim()}>{pending ? "Importing…" : "Import game"}</button>
      </div>
    </div>
    {error !== undefined && <ErrorNotice error={error} />}
  </form>;
}
