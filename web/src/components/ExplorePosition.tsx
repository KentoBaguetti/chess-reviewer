import { useEffect, useRef, useState } from "react";
import { api } from "../api";
import type { Color } from "../models";
import { Board } from "./Board";
import { ErrorNotice } from "./States";
import "./ExplorePosition.css";

type Step = Awaited<ReturnType<typeof api.explore>> & { move: string };
type Props = { initial: string; orientation: Color; decision?: string; onBack: () => void };

export function ExplorePosition({ initial, orientation, decision, onBack }: Props) {
  const [line, setLine] = useState<Step[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<unknown>();
  const pending = useRef<AbortController | null>(null);
  useEffect(() => () => pending.current?.abort(), []);
  const last = line.at(-1);
  const fen = last?.fen ?? initial;
  const white = fen.split(" ")[1] === "w";

  async function play(move: string, replace = false) {
    if (pending.current) return;
    const controller = new AbortController();
    pending.current = controller;
    setBusy(true);
    setError(undefined);
    const prefix = replace ? line.slice(0, -1) : line;
    try {
      const result = await api.explore(prefix.at(-1)?.fen ?? initial, move, controller.signal);
      if (!controller.signal.aborted) setLine([...prefix, { ...result, move }]);
    } catch (problem) {
      if (!controller.signal.aborted) setError(problem);
    } finally {
      if (!controller.signal.aborted) {
        pending.current = null;
        setBusy(false);
      }
    }
  }

  function rewind(length: number) {
    pending.current?.abort();
    pending.current = null;
    setBusy(false);
    setError(undefined);
    setLine(line.slice(0, length));
  }

  return <section className="decision-replay explore" aria-label="Explore position">
    <button type="button" className="text-button" onClick={onBack}>‹ Return to game</button>
    <div className="prompt-session">
      <div>
        <Board fen={fen} orientation={orientation} lastMove={last?.move} busy={busy}
          focusOnMount onMove={last?.outcome ? undefined : play} />
        <div className="decision-controls">
          <button type="button" className="secondary" disabled={!line.length && !busy}
            onClick={() => rewind(busy ? line.length : line.length - 1)}>{busy ? "Cancel search" : "Undo move"}</button>
          <button type="button" className="text-button" disabled={!line.length && !busy}
            onClick={() => rewind(0)}>Reset position</button>
        </div>
      </div>
      <div>
        <h2>{decision ? `Explore before ${decision}` : "Explore position"}</h2>
        <p role="status">{busy ? "Stockfish is checking the move…" : last?.outcome ? `End of line · ${last.outcome}`
          : `${white ? "White" : "Black"} to move. Play either side as the line develops.`}</p>
        {error !== undefined && <ErrorNotice error={error} />}
        {last && <>
          <div className="decision-line" aria-label="Variation" role="group">
            {line.map((step, i) => <button key={i} type="button" aria-current={step === last ? "step" : undefined}
              onClick={() => rewind(i + 1)}>{step.san}</button>)}
          </div>
          <h3>Expected score for {white ? "Black" : "White"}</h3>
          <dl className="explore-scores">
            <div><dt>Your line · {last.san}</dt><dd>{Math.round(last.score * 100)}%</dd></div>
            <div><dt>Stockfish · {last.bestSAN}</dt><dd>{Math.round(last.bestScore * 100)}%</dd></div>
          </dl>
          <div className="action-row">
            {last.reply && <button className="primary" type="button" disabled={busy}
              onClick={() => void play(last.reply!)}>Play reply {last.replySAN}</button>}
            {last.best !== last.move && <button className="secondary" type="button" disabled={busy}
              onClick={() => void play(last.best, true)}>Try {last.bestSAN} instead</button>}
          </div>
        </>}
        <p className="muted">Ungraded. Leaving discards this line. Scores count a draw as half a point. Stockfish evaluates each position without earlier repetitions.</p>
      </div>
    </div>
  </section>;
}
