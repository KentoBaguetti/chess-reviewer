import { useRef, useState } from "react";
import type { FormEvent } from "react";
import { api } from "../api";
import { formatTimeControl } from "../chess";
import type { Color, GameSummary } from "../models";
import { Link, navigate } from "../navigation";
import { useResource } from "../resources";
import { ArchiveImport } from "./ArchiveImport";
import { EmptyState, ErrorNotice, LoadState } from "./States";

const dateFormat = new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeZone: "UTC" });

function gameDate(value: string | null) {
  const date = value && new Date(value);
  return date && Number.isFinite(date.getTime()) ? dateFormat.format(date) : "Date unavailable";
}

const emptyFilters = { reviewStatus: "", result: "", playerColor: "", from: "", to: "" };
const choices = {
  reviewStatus: { label: "Review", options: { unreviewed: "Unreviewed", in_progress: "In progress", complete: "Complete" } },
  result: { label: "Result", options: { win: "Win", loss: "Loss", draw: "Draw", unknown: "Unknown" } },
  playerColor: { label: "My color", options: { white: "White", black: "Black" } },
};

export function Games() {
  const [offset, setOffset] = useState(0);
  const [filters, setFilters] = useState(emptyFilters);
  const active = (Object.keys(filters) as Array<keyof typeof filters>).filter(key => filters[key]);
  const query = new URLSearchParams(active.map(key => [key, filters[key]])).toString();
  const invalid = Boolean(filters.to && filters.from > filters.to);
  const games = useResource((signal) => api.games(offset, signal, invalid ? "" : query), offset + ":" + (invalid ? "" : query));
  function update(next: Partial<typeof filters>) {
    setFilters({ ...filters, ...next });
    setOffset(0);
  }
  const hasGames = Boolean(query || games.value?.total);

  return (
    <>
      <div className="page-heading">
        <h1>Games</h1>
        <p>Replay games and save mistakes for practice.</p>
      </div>
      <div className={`library ${hasGames ? "library-filled" : ""}`}>
        <section className="saved-games" aria-labelledby="saved-heading">
          <header className="section-heading">
            <h2 id="saved-heading">Game library</h2>
            {hasGames && <a className="import-shortcut" href="#import-games">Import games</a>}
            {!invalid && games.value && <span aria-live="polite">{games.value.total} {games.value.total === 1 ? "game" : "games"}</span>}
          </header>
          <details className="filter-panel">
            <summary>Filters{active.length > 0 && ` (${active.length})`}</summary>
            <div className="library-filters" role="group" aria-label="Filter games">
              {(Object.keys(choices) as Array<keyof typeof choices>).map((key) =>
                <label key={key}>{choices[key].label}
                  <select aria-label={choices[key].label} value={filters[key]} onChange={(event) => update({ [key]: event.target.value })}>
                    <option value="">All</option>
                    {Object.entries(choices[key].options).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
                  </select>
                </label>)}
              {(["from", "to"] as const).map((key) => <label key={key}>{key === "from" ? "From" : "To"} (UTC)
                <input type="date" value={filters[key]} onChange={(event) => update({ [key]: event.target.value })} />
              </label>)}
            </div>
          </details>
          {active.length > 0 && <div className="active-filters" role="group" aria-label="Active filters">
            {active.map(key => {
              const label = key === "from" || key === "to" ? `${key === "from" ? "From" : "To"} ${filters[key]} UTC`
                : Object.entries(choices[key].options).find(([value]) => value === filters[key])?.[1];
              return <button key={key} type="button" aria-label={`Remove ${label}`} onClick={() => update({ [key]: "" })}>
                {label} <span aria-hidden="true">×</span>
              </button>;
            })}
            <button type="button" className="text-button" onClick={() => update(emptyFilters)}>Clear filters</button>
          </div>}
          {invalid ? <p role="alert">Choose an end date on or after the start date.</p> :
          <LoadState resource={games}>{({ items, total, limit }) =>
            items.length === 0 && query ? <EmptyState title="No matching games"><p>Change or clear your filters to see more games.</p></EmptyState>
              : items.length === 0 ? <EmptyState title="No saved games"><p>Enter your Chess.com username or import a PGN to get started.</p></EmptyState>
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
          }</LoadState>}
        </section>
        <div className="library-import" id="import-games">
          <ArchiveImport onImported={games.reload} />
          <details className="pgn-fallback" open={!hasGames || undefined}>
            <summary>Paste a game or upload a PGN file</summary>
            <PGNImport />
          </details>
        </div>
      </div>
    </>
  );
}

export function GameRow({ game, resume = false }: { game: GameSummary; resume?: boolean }) {
  return <li>
    <Link className="game-row" href={`/games/${encodeURIComponent(game.id)}${resume ? "/review" : ""}`}>
      <span className="game-colors" aria-hidden="true"><i /><i /></span>
      <span className="game-row-title">
        <strong>{game.white || "White"} <span>vs.</span> {game.black || "Black"}</strong>
        <small>{[gameDate(game.playedAt), game.playerColor && (game.playerColor === "white" ? "White" : "Black"), choices.reviewStatus.options[game.reviewStatus], game.timeClass, formatTimeControl(game.timeControl)].filter(Boolean).join(" · ")}</small>
      </span>
      <span className="game-result">{resume ? "Resume" : game.result}</span>
      <span className="row-arrow" aria-hidden="true">›</span>
    </Link>
  </li>;
}

function PGNImport() {
  const [pgn, setPGN] = useState("");
  const [color, setColor] = useState<Color | "">("");
  const [error, setError] = useState<unknown>();
  const [pending, setPending] = useState(false);
  const [reading, setReading] = useState(false);
  const fileInput = useRef<HTMLInputElement>(null);

  async function importGame(event: FormEvent) {
    event.preventDefault();
    if (pending || reading || !pgn.trim()) return;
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
    if (!file || pending || reading) return;
    setReading(true);
    try {
      setError(undefined);
      if (file.size > 2 * 1024 * 1024) throw new Error("Choose a PGN file smaller than 2 MB.");
      setPGN(await file.text());
    } catch (problem) {
      setError(problem);
    } finally {
      setReading(false);
    }
  }

  return <form className="import-form" onSubmit={importGame}>
    <div className="import-input">
      <label htmlFor="pgn-text">Game notation</label>
      <textarea id="pgn-text" rows={5} value={pgn} disabled={pending || reading} spellCheck={false}
        onChange={(event) => setPGN(event.target.value)}
        placeholder={'[White "Player 1"]\n[Black "Player 2"]\n\n1. e4 e5 …'} />
    </div>
    <div className="import-actions">
      <label className="player-select">I played
        <select aria-label="Player color" value={color} disabled={pending || reading} onChange={(event) => setColor(event.target.value as Color | "")}>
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
        <button type="button" className="secondary" disabled={pending || reading} onClick={() => fileInput.current?.click()}>{reading ? "Reading…" : "Choose file"}</button>
        <button type="submit" className="primary" disabled={pending || reading || !pgn.trim()}>{pending ? "Importing…" : "Import game"}</button>
      </div>
    </div>
    {error !== undefined && <ErrorNotice error={error} />}
  </form>;
}
