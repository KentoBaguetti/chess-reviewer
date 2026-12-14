import { useEffect, useRef, useState } from "react";
import type { KeyboardEvent } from "react";
import { api } from "../api";
import { moveGroups, opposite, variationPositions } from "../chess";
import { scoreLabel } from "../evaluation";
import type { Color, Game, Highlight, ReviewSummary, ScorePoint } from "../models";
import { useResource } from "../resources";
import { Board } from "./Board";
import { EvaluatedBoard, EvaluationGraph } from "./Evaluation";
import { MoveVerdict } from "./MoveVerdict";
import { ExplorePosition } from "./ExplorePosition";
import { ReviewRetry } from "./ReviewRetry";
import { ErrorNotice, LoadState } from "./States";
import "./GuidedReview.css";

interface GuideProps {
  summary: ReviewSummary;
  events: Highlight[];
  ply: number;
  onSelect: (ply: number) => void;
  onBack: () => void;
}

export function GuidedReview(props: GuideProps) {
  const id = props.summary.gameId;
  const game = useResource((signal) => api.game(id, signal), id);
  const graph = useResource((signal) => api.analysis(id, signal), id);
  return <>
    {game.error !== undefined && <button type="button" className="text-button" onClick={props.onBack}>Back to summary</button>}
    {graph.error !== undefined && <ErrorNotice error={graph.error} retry={graph.reload} />}
    <LoadState resource={game}>{(record) =>
      <Timeline {...props} game={record} points={graph.value?.points ?? []} />}
    </LoadState>
  </>;
}

function Timeline({ game, summary, events, ply: requested, points, onSelect, onBack }:
  GuideProps & { game: Game; points: ScorePoint[] }) {
  const [flipped, setFlipped] = useState(false);
  const [mode, setMode] = useState<"game" | "compare" | "retry" | "explore">("game");
  const orientation = game.playerColor ?? "white";
  const bottom = flipped ? opposite(orientation) : orientation;
  const last = game.moves.length;
  const ply = Math.min(requested, last);
  const move = game.moves[ply - 1];
  const fen = move?.fen ?? game.initialFen;
  const before = game.moves[ply - 2]?.fen ?? game.initialFen;
  const mover = before.split(" ")[1] === "b" ? "black" : "white";
  const title = move ? `${before.split(" ")[5]}${mover === "white" ? "." : "..."} ${move.san}` : "Starting position";
  const current = events.find((item) => item.ply + 1 === ply);
  const strength = current && summary.strengths.includes(current);
  const previous = events.filter((item) => item.ply + 1 < ply).at(-1);
  const next = events.find((item) => item.ply + 1 > ply);
  const point = points.find((p) => p.ply === ply);
  const prior = points.find((p) => p.ply === ply - 1);
  const history = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const list = history.current;
    if (!list) return;
    const active = list.querySelector<HTMLElement>('[aria-current="step"]');
    if (!active) list.scrollTop = 0;
    else if (active.offsetTop < list.scrollTop || active.offsetTop + active.offsetHeight > list.scrollTop + list.clientHeight) {
      list.scrollTop = active.offsetTop - list.clientHeight / 2;
    }
  }, [ply, mode]);

  function goTo(position: number) {
    onSelect(Math.max(0, Math.min(last, position)));
  }

  function navigate(event: KeyboardEvent) {
    if (event.altKey || event.ctrlKey || event.metaKey || event.defaultPrevented ||
      (event.target as HTMLElement).closest("select, input, textarea")) return;
    if (event.key === "Escape") onBack();
    else if (event.key === "Home") goTo(0);
    else if (event.key === "End") goTo(last);
    else if (event.key === "ArrowLeft") goTo(event.shiftKey ? (previous ? previous.ply + 1 : ply) : ply - 1);
    else if (event.key === "ArrowRight") goTo(event.shiftKey ? (next ? next.ply + 1 : ply) : ply + 1);
    else return;
    event.preventDefault();
  }

  const resume = () => setMode("game");
  if (mode === "explore") return <ExplorePosition initial={current?.fen ?? fen} orientation={bottom}
    decision={current ? moveTitle(current) : undefined} onBack={resume} />;
  if (current && mode === "retry") return <ReviewRetry item={current} orientation={bottom} onBack={resume} />;
  if (current && mode === "compare") return <DecisionReplay item={current} orientation={bottom}
    isStrength={Boolean(strength)} onBack={resume} />;

  return <section aria-label="Guided game review" className="game-guide" onKeyDown={navigate}>
    <div className="guide-header">
      <button type="button" className="text-button" autoFocus onClick={onBack}>‹ Back to summary</button>
      <strong>{game.white || "White"} vs. {game.black || "Black"}</strong>
      <span>{game.result}</span>
    </div>
    <div className="guide-layout">
      <div className="guide-board">
        <EvaluatedBoard point={point} orientation={bottom}>
          <Board fen={fen} orientation={bottom} lastMove={move?.uci} verdict={current?.label} ply={ply} />
        </EvaluatedBoard>
        <div className="guide-steps" role="group" aria-label="Game navigation">
          <button type="button" className="secondary" aria-label="First position" title="First position (Home)"
            aria-disabled={!ply} onClick={() => goTo(0)}>⏮</button>
          <button type="button" className="secondary" aria-label="Previous move" title="Previous move (←)"
            aria-disabled={!ply} onClick={() => goTo(ply - 1)}>←</button>
          <button type="button" className="secondary" aria-label="Next move" title="Next move (→)"
            aria-disabled={ply === last} onClick={() => goTo(ply + 1)}>→</button>
          <button type="button" className="secondary" aria-label="Final position" title="Final position (End)"
            aria-disabled={ply === last} onClick={() => goTo(last)}>⏭</button>
          <button type="button" className="text-button" onClick={() => setFlipped(!flipped)}>Flip board</button>
        </div>
        {events.length > 0 && <div className="guide-jumps">
          <button type="button" className="secondary" aria-disabled={!previous} title="Shift + ←"
            onClick={() => previous && goTo(previous.ply + 1)}>Previous key moment</button>
          <button type="button" className="primary" aria-disabled={!next} title="Shift + →"
            onClick={() => next && goTo(next.ply + 1)}>Next key moment</button>
        </div>}
      </div>
      <div className="guide-notes">
        <section data-verdict={current?.label}
          aria-label="Move feedback">
          <div aria-live="polite" aria-atomic="true">
            <div className="guide-move">
              <h2>{title}</h2>
              {current && <MoveVerdict label={current.label} />}
              <span className="guide-context">{current ? `Key moment ${events.indexOf(current) + 1} of ${events.length}` :
                move ? game[mover] : `${events.length} key moments`}</span>
            </div>
            <p>{current?.explanation ?? (!move
              ? "Step through either side’s moves" + (next ? " or jump to a key moment." : ".")
              : ply === last ? `Final result · ${game.result}.`
              : `${game[opposite(mover)] || opposite(mover)} to move.`)}</p>
            {move && prior && point && <p className="guide-change">White’s evaluation <b>{scoreLabel(prior)} → {scoreLabel(point)}</b></p>}
          </div>
          {(current || ply < last) && <div className="action-row">
            {current && <button type="button" className="secondary" onClick={() => setMode("compare")}>Compare lines</button>}
            <button type="button" className="secondary" onClick={() => setMode("explore")}>Explore position</button>
            {current && !strength && <button type="button" className="primary" onClick={() => setMode("retry")}>Retry position</button>}
          </div>}
        </section>
        <div className="guide-notation" ref={history} role="group" aria-label="Move list">
          {moveGroups(game.moves, game.initialFen).map(({ number, white, black }) =>
            <div key={number}>
              <span>{number}.</span>
              {[white, black].map((entry, i) => {
                if (!entry) return <span key={i} />;
                const mark = events.find((item) => item.ply + 1 === entry.ply);
                return <button type="button" key={i} data-verdict={mark?.label} aria-current={entry.ply === ply ? "step" : undefined}
                  onClick={() => goTo(entry.ply)}>
                  {entry.san}{mark && <MoveVerdict label={mark.label} />}
                </button>;
              })}
            </div>)}
        </div>
        {points.length > 0 && <EvaluationGraph points={points} ply={ply} onSelect={goTo} compact />}
      </div>
    </div>
  </section>;
}

export function moveTitle(item: Highlight) {
  const number = item.fen.split(" ")[5];
  return `${number}${item.side === "white" ? "." : "..."} ${item.playedSAN[0]}`;
}

function DecisionReplay({ item, isStrength, orientation, onBack }: { item: Highlight; isStrength: boolean; orientation: Color; onBack: () => void }) {
  const [alternative, setAlternative] = useState(false);
  const [showArrow, setShowArrow] = useState(true);
  const [index, setIndex] = useState(0);
  const moves = alternative ? item.alternativeLine : item.playedLine;
  const san = alternative ? item.alternativeSAN : item.playedSAN;
  const positions = variationPositions(item.fen, moves);
  const final = positions.length - 1;
  const nextMove = showArrow && index < final ? moves[index] : undefined;
  const side = positions[index].split(" ")[1] === "w" ? "White" : "Black";
  const guide = index % 2 === 1 ? "reply" : index > 0 ? "continuation" :
    !alternative ? "played" : isStrength ? "weaker" : "recommended";
  const caption = { reply: "Opponent reply", continuation: "Continuation", played: "Your move",
    weaker: "Weaker alternative", recommended: "Recommended move" }[guide];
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
    <button type="button" className="text-button" autoFocus onClick={onBack}><span aria-hidden="true">‹ </span>Return to game</button>
    <div className="prompt-session">
      <div data-guide={nextMove ? guide : undefined}>
        <Board fen={positions[index]} orientation={orientation} lastMove={moves[index - 1]} ply={index} guideMove={nextMove} />
        <div className="decision-controls">
          <button type="button" className="secondary" aria-label="Previous move" title="Previous move (←)"
            aria-disabled={index === 0} onClick={() => goTo(index - 1)}>←</button>
          <span aria-live="polite">{index ? `${san[index - 1]} · ${index} of ${final}` : "Before your move"}</span>
          <button type="button" className="secondary" aria-label="Next move" title="Next move (→)"
            aria-disabled={index === final} onClick={() => goTo(index + 1)}>→</button>
        </div>
      </div>
      <div>
        <h2>{moveTitle(item)} <MoveVerdict label={item.label} /></h2>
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
        <div className="decision-guide">
          <label><input type="checkbox" checked={showArrow} onChange={(event) => setShowArrow(event.target.checked)} />
            Show next move</label>
          <span role="status">{nextMove ? `${caption} · ${side} ${san[index]}` : index === final ? "End of line" : ""}</span>
        </div>
        <p className="muted">{alternative ? comparison :
          final === 1 ? "This is the move you played." : "The first move is yours. Stockfish suggests the continuation."}</p>
      </div>
    </div>
  </section>;
}
