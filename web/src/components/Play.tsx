import { useEffect, useRef, useState } from "react";
import { api } from "../api";
import { opposite, variationPositions } from "../chess";
import { ApiError } from "../errors";
import type { PlayGame, PlaySource, PlayTurn } from "../models";
import { Link, navigate } from "../navigation";
import { continuationPGN } from "../playReview";
import { useResource } from "../resources";
import { Board } from "./Board";
import { EmptyState, ErrorNotice, Loading, LoadState } from "./States";

export function playHref(source: PlaySource) {
  if ("fen" in source) return "/play?" + new URLSearchParams(source);
  return "/play?" + new URLSearchParams("promptId" in source
    ? { prompt: source.promptId } : { game: source.gameId, ply: String(source.ply) }).toString();
}

export function PlaySetupPage({ search }: { search: URLSearchParams }) {
  const promptId = search.get("prompt");
  const gameId = search.get("game");
  const fen = search.get("fen");
  const playerColor = search.get("playerColor");
  if (fen && (playerColor === "white" || playerColor === "black")) return <PlaySetup source={{ fen, playerColor }} />;
  if (promptId) return <PlaySetup source={{ promptId }} />;
  if (gameId) return <PlaySetup source={{ gameId, ply: Number(search.get("ply") ?? "0") }} />;
  return <EmptyState title="Choose a position"><Link href="/games">Go to games</Link></EmptyState>;
}

function PlaySetup({ source }: { source: PlaySource }) {
  const [input, setInput] = useState<{ requestId: string; rating?: number }>(() => ({ requestId: crypto.randomUUID() }));
  const [rating, setRating] = useState("");
  const game = useResource((signal) => api.startPlay(source, input, signal), input.requestId);
  const id = game.value?.id;
  useEffect(() => {
    if (id) navigate(`/play/${encodeURIComponent(id)}`, true);
  }, [id]);
  const needsRating = game.error instanceof ApiError && game.error.code === "player_rating_required";
  return <>
    <div className="page-heading"><h1>Play vs. Stockfish</h1></div>
    {game.loading || id ? <Loading text="Setting up the position…" /> : needsRating ?
      <form className="play-rating-form" onSubmit={(event) => {
        event.preventDefault();
        setInput({ requestId: crypto.randomUUID(), rating: Number(rating) });
      }}>
        <p>Enter your rating so Chess Lab can set an engine rating for this game.</p>
        <div className="action-row">
          <label className="player-select">Your rating
            <input type="number" required min={100} max={5000} value={rating} onChange={(event) => setRating(event.target.value)} />
          </label>
          <button type="submit" className="primary">Start game</button>
        </div>
      </form> : game.error !== undefined && <ErrorNotice error={game.error} retry={game.reload} />}
    <Link className="back-link" href={"fen" in source ? "/learning/openings" : "gameId" in source ? sourceHref(source.gameId, source.ply) : "/practice"}>
      {"fen" in source ? "Back to openings" : "gameId" in source ? "Back to replay" : "Back to practice"}
    </Link>
  </>;
}

function sourceHref(gameId: string, ply: number) {
  return `/games/${encodeURIComponent(gameId)}?ply=${ply}`;
}

export function PlayPage({ gameId }: { gameId: string }) {
  const game = useResource((signal) => api.playGame(gameId, signal), gameId);
  return <LoadState resource={game}>{(value) => <Playing key={value.id} initial={value} reload={game.reload} />}</LoadState>;
}

function Playing({ initial, reload }: { initial: PlayGame; reload: () => void }) {
  const [game, setGame] = useState(initial);
  const [pending, setPending] = useState<PlayTurn>();
  const [failed, setFailed] = useState<PlayTurn>();
  const [error, setError] = useState<unknown>();
  const [saving, setSaving] = useState(false);
  const [savedHref, setSavedHref] = useState<string>();
  const busy = useRef(false);
  const active = useRef(true);

  useEffect(() => {
    active.current = true;
    return () => { active.current = false; };
  }, []);

  async function submit(turn: PlayTurn) {
    if (busy.current || game.result !== "*") return;
    busy.current = true;
    setPending(turn);
    setFailed(undefined);
    setError(undefined);
    try {
      const next = await api.playTurn(game.id, turn);
      if (active.current) setGame(next);
    } catch (problem) {
      if (active.current) {
        setError(problem);
        if (!(problem instanceof ApiError) || problem.retryable) setFailed(turn);
      }
    } finally {
      busy.current = false;
      if (active.current) setPending(undefined);
    }
  }

  function play(action: PlayTurn["action"], move?: string) {
    void submit({ requestId: crypto.randomUUID(), version: game.version, action, move });
  }

  async function saveAndReview() {
    if (busy.current) return;
    busy.current = true;
    setSaving(true);
    setError(undefined);
    try {
      const source = game.openingFen ? undefined : await api.game(game.gameId);
      if (!active.current) return;
      const { gameId, existing } = await api.importPGN(continuationPGN(game, source), game.playerColor);
      const href = `/games/${encodeURIComponent(gameId)}`;
      if (active.current) setSavedHref(href);
      // Replay tracks the job and lets the player resume an existing review.
      if (!existing) await api.startAnalysis(gameId);
      if (active.current) navigate(href);
    } catch (problem) {
      if (active.current) setError(problem);
    } finally {
      busy.current = false;
      if (active.current) setSaving(false);
    }
  }

  const ended = game.result !== "*";
  const stale = !ended && error instanceof ApiError && error.status === 409;
  const locked = Boolean(pending || failed || stale);
  const optimistic = pending?.move && variationPositions(game.fen, [pending.move])[1];
  const source = game.openingFen ? "/learning/openings" : sourceHref(game.gameId, game.startPly);
  const again = game.openingFen ? playHref({ fen: game.openingFen, playerColor: game.playerColor })
    : playHref({ gameId: game.gameId, ply: game.startPly });

  return <>
    <Link className="back-link" href={source}><span aria-hidden="true">‹</span> {game.openingFen ? "Openings" : "Source position"}</Link>
    <header className="page-heading">
      <h1>Play vs. Stockfish</h1>
      <p>You {game.playerRating} · Stockfish {game.engineRating}</p>
      {game.targetRating !== game.engineRating && <p>Target {game.targetRating} · Stockfish is playing at its supported rating limit.</p>}
    </header>
    <div className="replay-layout">
      <div>
        <div className="board-player"><span className={`color-dot ${opposite(game.playerColor)}`} />Stockfish</div>
        <Board fen={optimistic || game.fen} orientation={game.playerColor}
          lastMove={optimistic ? pending?.move : game.line.at(-1)?.uci}
          ply={game.line.length + Number(Boolean(optimistic))}
          onMove={ended ? undefined : (move) => play("move", move)} busy={locked} />
        <div className="board-player bottom"><span className={`color-dot ${game.playerColor}`} />You</div>
        {!ended && error !== undefined && <ErrorNotice error={error} retry={stale ? reload : failed ? () => { void submit(failed); } : undefined}
          retryLabel={stale ? "Reload game" : undefined} />}
      </div>
      <aside className="replay-side">
        <header className="section-heading"><h2>Continuation</h2></header>
        <div className="panel-content">
          <p role="status">{ended ? resultText(game) : pending ? "Stockfish is replying…" : "Your move"}</p>
          {game.line.length > 0 && <p className="drill-line" aria-label="Moves played">{game.line.map(({ san }) => san).join(" · ")}</p>}
          {ended && error !== undefined && <ErrorNotice error={error} />}
          <div className="action-row prompt-controls">
            {ended && game.line.length > 0 && (savedHref && !saving ?
              <Link className="primary" href={savedHref}>Open saved game</Link> :
              <button type="button" className="primary" disabled={saving} onClick={saveAndReview}>
                {saving ? "Saving…" : "Save and review"}
              </button>)}
            {!ended && game.line.length >= 2 && <button className="secondary" type="button" disabled={locked} onClick={() => play("undo")}>Undo last turn</button>}
            {ended ? <Link className="secondary" href={again}>Play again</Link> :
              <button type="button" className="secondary" disabled={locked} onClick={() => play("resign")}>Resign</button>}
          </div>
        </div>
      </aside>
    </div>
  </>;
}

function resultText(game: PlayGame) {
  if (game.endReason === "repetition") return "Draw by repetition.";
  if (game.result === "1/2-1/2") return "Draw.";
  if (game.endReason === "resignation") return "You resigned.";
  const won = game.result === (game.playerColor === "white" ? "1-0" : "0-1");
  return won ? "Checkmate. You won." : "Checkmate. Stockfish won.";
}
