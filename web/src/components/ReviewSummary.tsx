import { useRef, useState } from "react";
import type { KeyboardEvent } from "react";
import { api } from "../api";
import { boardFromFen, variationPositions } from "../chess";
import type { Highlight, ReviewSummary as Summary } from "../models";
import { navigate } from "../navigation";
import { useResource } from "../resources";
import { Board } from "./Board";
import { PieceIcon } from "./PieceIcon";
import { ErrorNotice, LoadState } from "./States";
import { PositionPreview, PreviewContext, usePreview } from "./PositionPreview";
import "./ReviewSummary.css";

export function ReviewSummary({ gameId }: { gameId: string }) {
  const summary = useResource((signal) => api.reviewSummary(gameId, signal), gameId);
  return <LoadState resource={summary}>{(data) => <Decisions summary={data} />}</LoadState>;
}

function Decisions({ summary }: { summary: Summary }) {
  const [selected, setSelected] = useState<Highlight>();
  const [exploring, setExploring] = useState(false);
  function open(item: Highlight) {
    setSelected(item);
    setExploring(true);
  }
  if (selected && exploring) return <DecisionReplay item={selected} isStrength={summary.strengths.includes(selected)}
    onBack={() => setExploring(false)} />;

  return <section className="review-overview" aria-label="Review summary">
    {summary.legacy ? <LegacyReview gameId={summary.gameId} /> : <Accuracy {...summary.accuracy} />}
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
    {preview && <PositionPreview item={preview} title={moveTitle(preview)}
      positive={summary.strengths.includes(preview)} />}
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

function moveTitle(item: Highlight) {
  const number = item.fen.split(" ")[5];
  return `${number}${item.side === "white" ? "." : "..."} ${item.playedSAN[0]}`;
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
        data-preview={preview?.item === item || undefined}
        onMouseEnter={() => preview?.select(item)} onFocus={() => preview?.select(item)}
        autoFocus={previous === item} onClick={() => onSelect(item)}>
        {piece && <PieceIcon {...piece} />}
        <span><strong>{move}</strong> <b>{item.label}</b>
          <span id={`decision-${item.ply}`}>{item.explanation}</span>
        </span>
        <span aria-hidden="true">›</span>
      </button>;
    })}
  </section>;
}

function DecisionReplay({ item, isStrength, onBack }: { item: Highlight; isStrength: boolean; onBack: () => void }) {
  const [alternative, setAlternative] = useState(false);
  const [index, setIndex] = useState(0);
  const moves = alternative ? item.alternativeLine : item.playedLine;
  const san = alternative ? item.alternativeSAN : item.playedSAN;
  const positions = variationPositions(item.fen, moves);
  const final = positions.length - 1;
  const comparison = isStrength
    ? "Compare your move with this weaker alternative."
    : "Stockfish recommends this stronger continuation.";

  function goTo(step: number) {
    setIndex(Math.max(0, Math.min(final, step)));
  }
  function navigateLine(event: KeyboardEvent) {
    if (event.altKey || event.ctrlKey || event.metaKey || event.defaultPrevented) return;
    if (event.key === "ArrowLeft") goTo(index - 1);
    else if (event.key === "ArrowRight") goTo(index + 1);
    else if (event.key === "Home") goTo(0);
    else if (event.key === "End") goTo(final);
    else if (event.key === "Escape") onBack();
    else return;
    event.preventDefault();
  }

  return <section className="decision-replay" aria-label="Decision replay" onKeyDown={navigateLine}>
    <button type="button" className="text-button" autoFocus onClick={onBack}><span aria-hidden="true">‹ </span>Back to summary</button>
    <div className="prompt-session">
      <div>
        <Board fen={positions[index]} orientation={item.side} lastMove={moves[index - 1]} ply={index} />
        <div className="decision-controls">
          <button type="button" className="secondary" aria-label="Previous move" title="Previous move (←)"
            aria-disabled={index === 0} onClick={() => goTo(index - 1)}>←</button>
          <span aria-live="polite">{index ? `${san[index - 1]} · ${index} of ${final}` : "Before your move"}</span>
          <button type="button" className="secondary" aria-label="Next move" title="Next move (→)"
            aria-disabled={index === final} onClick={() => goTo(index + 1)}>→</button>
        </div>
      </div>
      <div>
        <h2>{moveTitle(item)} · {item.label}</h2>
        <p>{item.explanation}</p>
        <div className="action-row">
          {["Played move", "Alternative"].map((label, line) =>
            <button type="button" key={label} className="secondary toggle" aria-pressed={alternative === Boolean(line)}
              onClick={() => { setAlternative(Boolean(line)); setIndex(0); }}>{label}</button>)}
        </div>
        <div className="decision-line" role="group" aria-label="Line moves">
          {san.slice(0, final).map((move, i) => <button type="button" key={i}
            aria-current={index === i + 1 ? "step" : undefined} onClick={() => goTo(i + 1)}>{move}</button>)}
        </div>
        <p className="muted">{alternative ? comparison :
          final === 1 ? "This is the move you played." : "The first move is yours. Stockfish suggests the continuation."}</p>
      </div>
    </div>
  </section>;
}
