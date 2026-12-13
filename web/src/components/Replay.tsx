import { useState } from "react";
import type { KeyboardEvent } from "react";
import { api } from "../api";
import { formatTimeControl, moveGroups, opposite } from "../chess";
import type { Color, Game } from "../models";
import { Link } from "../navigation";
import { useResource } from "../resources";
import { AnalysisPanel, EvaluatedBoard } from "./Evaluation";
import { Board } from "./Board";
import { ErrorNotice, LoadState } from "./States";
import { playHref } from "./Play";

export function GamePage({ gameId, search }: { gameId: string; search: URLSearchParams }) {
  const game = useResource((signal) => api.game(gameId, signal), gameId);
  return <>
    <Link className="back-link" href="/games"><span aria-hidden="true">‹</span> Games</Link>
    <LoadState resource={game}>{(value) => <Replay key={value.id} game={value}
      initialPly={Number(search.get("ply") ?? 0)} existing={search.get("existing") === "1"} />}</LoadState>
  </>;
}

export function Replay({ game: baseGame, initialPly, existing }: { game: Game; initialPly: number; existing: boolean }) {
  const [game, setGame] = useState(baseGame);
  const [ply, setPly] = useState(Math.min(game.moves.length, Math.max(0, Number.isSafeInteger(initialPly) ? initialPly : 0)));
  const [exploring, setExploring] = useState(false);
  const analysis = useResource(
    (signal) => exploring ? api.analysis(game.id, signal) : Promise.resolve(undefined),
    `${game.id}:${game.playerColor}:${exploring}`,
  );
  const [flipped, setFlipped] = useState(false);
  const [error, setError] = useState<unknown>();
  const [notice, setNotice] = useState("");
  const [savingColor, setSavingColor] = useState(false);
  const current = game.moves[ply - 1];
  const next = game.moves[ply];
  const orientation = flipped ? opposite(game.playerColor ?? "white") : game.playerColor ?? "white";
  const groups = moveGroups(game.moves, game.initialFen);

  function goTo(requestedPly: number) {
    const nextPly = Math.max(0, Math.min(game.moves.length, requestedPly));
    setPly(nextPly);
    setNotice("");
    const url = new URL(window.location.href);
    if (nextPly > 0) url.searchParams.set("ply", String(nextPly));
    else url.searchParams.delete("ply");
    window.history.replaceState(null, "", url);
  }

  async function chooseColor(color: Color) {
    setError(undefined);
    setSavingColor(true);
    try {
      setGame(await api.setPlayerColor(game.id, color));
      setExploring(false);
      setFlipped(false);
    } catch (problem) {
      setError(problem);
    } finally {
      setSavingColor(false);
    }
  }

  function navigateReplay(event: KeyboardEvent) {
    const target = event.target as HTMLElement;
    if (event.defaultPrevented || event.altKey || event.ctrlKey || event.metaKey || target.closest("select, input, textarea")) return;
    const position = event.key === "ArrowLeft" ? ply - 1 : event.key === "ArrowRight" ? ply + 1
      : event.key === "Home" ? 0 : event.key === "End" ? game.moves.length : undefined;
    if (position !== undefined) {
      event.preventDefault();
      goTo(position);
    }
  }

  const board = <Board fen={current?.fen ?? game.initialFen} orientation={orientation} lastMove={current?.uci} ply={ply}
    onMove={(played) => {
      if (played === next?.uci) goTo(ply + 1);
      else setNotice(next ? "Use the recorded move to advance the replay." : "You’re at the end of the game.");
    }} />;

  return <>
    <header className="page-heading replay-heading">
      <div>
        <h1>{game.white || "White"} <span>vs.</span> {game.black || "Black"}</h1>
        <p>{[game.timeClass, formatTimeControl(game.timeControl), game.result].filter(Boolean).join(" · ")}</p>
      </div>
      <label className="player-select">I played
        <select aria-label="Player color" value={game.playerColor ?? ""} disabled={savingColor}
          onChange={(event) => { void chooseColor(event.target.value as Color); }}>
          <option value="" disabled>Choose color</option>
          <option value="white">White</option>
          <option value="black">Black</option>
        </select>
      </label>
    </header>
    {existing && <p className="notice" role="status">This game is already in your library.</p>}
    {error !== undefined && <ErrorNotice error={error} />}
    <section className="replay-layout" aria-label="Game replay" onKeyDown={navigateReplay}>
      <div>
        <div className="board-player"><span className={`color-dot ${opposite(orientation)}`} />{game[opposite(orientation)] || opposite(orientation)}</div>
        {exploring && analysis.value ? <EvaluatedBoard orientation={orientation}
          point={analysis.value.points.find((point) => point.ply === ply)}>{board}</EvaluatedBoard> : board}
        <div className="board-player bottom"><span className={`color-dot ${orientation}`} />{game[orientation] || orientation}</div>
        <Link className="secondary move-notice" href={playHref({ gameId: game.id, ply })}>Play vs. Stockfish</Link>
        {notice && <p className="move-notice" role="status">{notice}</p>}
      </div>
      <div className="replay-panels"><aside className="replay-side">
        <header className="section-heading">
          <h2>Move list</h2>
          <span aria-live="polite">{current ? `Move ${groups.find((row) => row.white === current || row.black === current)?.number ?? ply} · ${current.san}` : "Starting position"}</span>
        </header>
        {groups.length === 0
          ? <p className="empty-moves">This game has no recorded moves.</p>
          : <table className="moves">
            <thead><tr><th scope="col">Move</th><th scope="col">White</th><th scope="col">Black</th></tr></thead>
            <tbody>{groups.map(({ number, white, black }) => <tr key={number}>
              <th scope="row">{number}</th>
              {[white, black].map((move, index) => <td key={index}>{move &&
                <button type="button" aria-current={move.ply === ply ? "step" : undefined}
                  onClick={() => goTo(move.ply)}>{move.san}</button>}</td>)}
            </tr>)}</tbody>
          </table>}
        <div className="replay-controls">
          <button className="secondary" type="button" title="First position (Home)" aria-label="First position" disabled={ply === 0} onClick={() => goTo(0)}>⏮</button>
          <button className="secondary" type="button" title="Previous move (←)" aria-label="Previous move" disabled={ply === 0} onClick={() => goTo(ply - 1)}>←</button>
          <button className="secondary" type="button" title="Next move (→)" aria-label="Next move" disabled={!next} onClick={() => goTo(ply + 1)}>→</button>
          <button className="secondary" type="button" title="Final position (End)" aria-label="Final position" disabled={!next} onClick={() => goTo(game.moves.length)}>⏭</button>
          <button className="secondary flip" type="button" onClick={() => setFlipped(!flipped)}>Flip board</button>
        </div>
      </aside><AnalysisPanel game={game} ply={ply} onSelect={goTo}
        analysis={exploring ? analysis : undefined} onToggle={setExploring} /></div>
    </section>
  </>;
}
