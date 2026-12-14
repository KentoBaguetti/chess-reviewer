import { useRef, useState } from "react";
import { GuidedReview, moveTitle } from "./GuidedReview";
import { api } from "../api";
import { boardFromFen } from "../chess";
import type { Highlight, ReviewSummary as Summary } from "../models";
import { navigate } from "../navigation";
import { useResource } from "../resources";
import { MoveVerdict } from "./MoveVerdict";
import { PieceIcon } from "./PieceIcon";
import { ErrorNotice, LoadState } from "./States";
import { PositionPreview, PreviewContext, usePreview } from "./PositionPreview";
import "./ReviewSummary.css";

export function ReviewSummary({ gameId, reveal }: { gameId: string; reveal: boolean }) {
  const summary = useResource((signal) => api.reviewSummary(gameId, signal, reveal), `${gameId}:${reveal}`);
  return <LoadState resource={summary}>{(data) => <Decisions summary={data} />}</LoadState>;
}

function Decisions({ summary }: { summary: Summary }) {
  const [ply, setPly] = useState<number | null>(() => {
    const value = new URLSearchParams(location.search).get("ply");
    return value !== null && Number.isSafeInteger(Number(value)) && Number(value) >= 0 ? Number(value) : null;
  });
  const [selected, setSelected] = useState<Highlight>();
  // Highlights describe the position before a move. The score graph and
  // game history reference the resulting position, one half-move later.
  const events = [...summary.strengths, ...summary.improvements].sort((a, b) => a.ply - b.ply);
  function select(position: number | null) {
    const url = new URL(location.href);
    if (position === null) url.searchParams.delete("ply");
    else url.searchParams.set("ply", String(position));
    window.history.replaceState(null, "", url);
    setPly(position);
  }
  function open(item: Highlight) {
    setSelected(item);
    select(item.ply + 1);
  }
  if (ply !== null) return <GuidedReview summary={summary} events={events} ply={ply}
    onSelect={select} onBack={() => select(null)} />;

  return <section className="review-overview" aria-label="Review summary">
    {summary.legacy ? <LegacyReview gameId={summary.gameId} /> : <Accuracy {...summary.accuracy} />}
    <div className="action-row review-start">
      <button type="button" className="primary" onClick={() => { setSelected(undefined); select(0); }}>Review full game</button>
      {events.length > 0 && <button type="button" className="secondary" onClick={() => open(events[0])}>
        First key moment</button>}
    </div>
    <div className="decision-columns">
      <DecisionList summary={summary} previous={selected} onSelect={open} />
    </div>
  </section>;
}

function DecisionList({ summary, previous, onSelect }: {
  summary: Summary; previous?: Highlight; onSelect: (item: Highlight) => void;
}) {
  const [preview, setPreview] = useState(() => previous ??
    [...summary.strengths, ...summary.improvements].sort((a, b) => a.ply - b.ply)[0]);
  return <PreviewContext.Provider value={{ item: preview, select: setPreview }}>
    {preview && <PositionPreview item={preview} title={moveTitle(preview)} />}
    <Highlights title="What went well" items={summary.strengths} positive
      empty={summary.legacy ? "Reanalyze to look for strong moves." : "No standout moves met the highlight criteria."}
      onSelect={onSelect} previous={previous} />
    <Highlights title="What to improve" items={summary.improvements}
      empty="No decisions met the threshold for a retry."
      onSelect={onSelect} previous={previous} />
  </PreviewContext.Provider>;
}

function Accuracy({ within, total }: Summary["accuracy"]) {
  return <div className="review-accuracy">
    <h2>Moves within tolerance</h2>
    {total > 0 ? <p><strong>{Math.round(100 * within / total)}%</strong> · {within} of {total} {total === 1 ? "decision" : "decisions"}</p>
      : <p>Unavailable</p>}
    <details>
      <summary>How this works</summary>
      <p>Stockfish estimates your expected score before and after each decision. A move counts if it cost
        at most 3 percentage points and you didn’t miss or allow a forced mate. The scan excludes positions
        with only one legal move or no reliable score. Highlights get a deeper check.</p>
    </details>
  </div>;
}

function LegacyReview({ gameId }: { gameId: string }) {
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<unknown>();
  const button = useRef<HTMLButtonElement>(null);

  async function reanalyze() {
    setPending(true);
    setError(undefined);
    try {
      await api.startAnalysis(gameId);
      // The game page already follows analysis progress and supports cancellation.
      if (button.current) navigate(`/games/${encodeURIComponent(gameId)}`);
    } catch (problem) {
      setPending(false);
      setError(problem);
    }
  }

  return <>
    <div className="notice">
      <p id="reanalysis-effects">Reanalyze to see strengths and accuracy. This starts a fresh review.
        Your previous completion and confirmed themes for this game will stop counting toward Rapid progress
        and your weakness profile. Saved exercises, due dates and practice history stay the same.</p>
      <button type="button" className="secondary" aria-describedby="reanalysis-effects" disabled={pending} ref={button} onClick={() => void reanalyze()}>
        {pending ? "Starting…" : "Reanalyze game"}
      </button>
    </div>
    {error !== undefined && <ErrorNotice error={error} />}
  </>;
}

function Highlights({ title, items, positive, empty, onSelect, previous }: {
  title: string; items: Highlight[]; positive?: boolean; empty: string;
  onSelect: (item: Highlight) => void; previous?: Highlight;
}) {
  const preview = usePreview();
  return <section aria-label={title} className={positive ? "review-strengths" : "review-improvements"}>
    <header className="section-heading"><h2>{title}</h2>
      <span>{items.length} {items.length === 1 ? "highlight" : "highlights"}</span>
    </header>
    {items.length === 0 && <p className="muted">{empty}</p>}
    {items.map((item) => {
      const from = item.playedLine[0].slice(0, 2);
      const piece = boardFromFen(item.fen).get(from);
      const move = moveTitle(item);
      return <button type="button" key={item.ply} className="review-decision"
        aria-label={`${move} · ${item.label}`} aria-describedby={`decision-${item.ply}`}
        data-verdict={item.label} data-preview={preview?.item === item || undefined}
        onMouseEnter={() => preview?.select(item)} onFocus={() => preview?.select(item)}
        autoFocus={previous === item} onClick={() => onSelect(item)}>
        {piece && <PieceIcon {...piece} />}
        <span className="decision-title"><strong>{move}</strong><MoveVerdict label={item.label} /></span>
        <span className="decision-explanation" id={`decision-${item.ply}`}>{item.explanation}</span>
        <span aria-hidden="true">›</span>
      </button>;
    })}
  </section>;
}
