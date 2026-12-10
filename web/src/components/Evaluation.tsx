import { useEffect, useRef, useState } from "react";
import { api } from "../api";
import { ApiError } from "../errors";
import type { Game, ScorePoint } from "../models";
import { Link } from "../navigation";
import { useResource } from "../resources";
import { activeJob, JobStatus, useJob } from "./Jobs";
import { ErrorNotice, Loading } from "./States";

export function AnalysisPanel({ game, ply, onSelect }: { game: Game; ply: number; onSelect: (ply: number) => void }) {
  const recent = useResource(api.jobs, game.id);
  const [id, setId] = useState<string>();
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<unknown>();
  const [exploring, setExploring] = useState(false);
  const initial = recent.value?.items.find((job) => job.kind === "analysis" && job.gameId === game.id);
  const job = useJob(id ?? initial?.id);
  const now = job.value ?? (id ? undefined : initial);
  const running = activeJob(now);

  async function start() {
    setPending(true);
    setError(undefined);
    try {
      const { jobId } = await api.startAnalysis(game.id);
      setId(jobId);
      job.reload();
    } catch (problem) {
      setError(problem);
    } finally {
      setPending(false);
    }
  }

  async function cancel() {
    if (!now || pending) return;
    setPending(true);
    setError(undefined);
    try {
      await api.cancel(now.id);
      job.reload();
    } catch (problem) {
      setError(problem);
    } finally {
      setPending(false);
    }
  }

  return <section className="analysis-panel" aria-labelledby="analysis-heading">
    <header className="section-heading"><h2 id="analysis-heading">Analysis</h2></header>
    <div className="panel-content">
      <div className="action-row">
        {game.playerColor && !running && now?.state !== "completed" && <button type="button" className="primary"
          disabled={pending} onClick={() => { void start(); }}>
          {now?.state === "cancelled" ? "Resume analysis" : now?.state === "failed" ? "Retry analysis" : "Analyze game"}
        </button>}
        {(now?.state === "completed" || game.reviewStatus !== "unreviewed") && <>
          <Link className="primary" href={`/games/${encodeURIComponent(game.id)}/review`}>Open review</Link>
          <button className="secondary" type="button" aria-expanded={exploring} onClick={() => setExploring(!exploring)}>
            {exploring ? "Hide evaluation" : "Show evaluation"}
          </button>
        </>}
      </div>
      {!game.playerColor && <p className="muted">Choose which color you played to analyze your decisions.</p>}
      {now && <JobStatus job={now} pending={pending} onCancel={() => { void cancel(); }} />}
      {error !== undefined && <ErrorNotice error={error} />}
      {job.error !== undefined && <ErrorNotice error={job.error} retry={job.reload} />}
      {exploring && <GameGraph game={game} ply={ply} onSelect={onSelect} />}
    </div>
  </section>;
}

function GameGraph({ game, ply, onSelect }: { game: Game; ply: number; onSelect: (ply: number) => void }) {
  const analysis = useResource((signal) => api.analysis(game.id, signal), game.id);
  if (analysis.error) {
    return analysis.error instanceof ApiError && analysis.error.status === 404
      ? <p className="muted">Evaluation will appear after analysis completes.</p>
      : <ErrorNotice error={analysis.error} retry={analysis.reload} />;
  }
  if (!analysis.value) return <Loading text="Loading evaluation…" />;
  if (!analysis.value.points.length) return <p className="muted">This game has no evaluated positions.</p>;
  return <ScoreChart points={analysis.value.points} ply={ply} onSelect={onSelect} />;
}

function scoreValue(point: ScorePoint): number | null {
  if (point.mate !== null) return Math.sign(point.mate) || 1;
  if (point.centipawns !== null) return Math.tanh(point.centipawns / 400);
  if (point.expectedScore !== null) return point.expectedScore * 2 - 1;
  return null;
}

function scoreLabel(point: ScorePoint) {
  if (point.mate !== null) return point.mate === 0 ? "Checkmate" : `${point.mate > 0 ? "White" : "Black"} mate in ${Math.abs(point.mate)}`;
  if (point.centipawns !== null) return new Intl.NumberFormat(undefined, { signDisplay: "exceptZero", minimumFractionDigits: 2, maximumFractionDigits: 2 }).format(point.centipawns / 100);
  if (point.expectedScore !== null) return `${Math.round(point.expectedScore * 100)}% expected score`;
  return "Score unavailable";
}

export function ScoreChart({ points, ply, onSelect }: { points: ScorePoint[]; ply: number; onSelect: (ply: number) => void }) {
  const canvas = useRef<HTMLCanvasElement>(null);
  const largestPly = Math.max(1, points.at(-1)?.ply ?? 0);
  const selected = points.find((point) => point.ply === ply);

  useEffect(() => {
    const element = canvas.current;
    const context = element?.getContext("2d");
    if (!element || !context) return;
    const draw = () => {
      const { width, height } = element.getBoundingClientRect();
      const density = window.devicePixelRatio || 1;
      element.width = width * density;
      element.height = height * density;
      context.setTransform(density, 0, 0, density, 0, 0);
      const x = (position: number) => 6 + (width - 12) * position / largestPly;
      const y = (value: number) => height / 2 - (height / 2 - 6) * value;
      context.strokeStyle = "#95a3aa";
      context.beginPath();
      context.moveTo(0, height / 2);
      context.lineTo(width, height / 2);
      context.stroke();
      context.strokeStyle = "#254e68";
      context.lineWidth = 2;
      let drawLine = false;
      context.beginPath();
      for (const point of points) {
        const value = scoreValue(point);
        if (value === null) {
          drawLine = false;
        } else if (drawLine) {
          context.lineTo(x(point.ply), y(value));
        } else {
          context.moveTo(x(point.ply), y(value));
          drawLine = true;
        }
      }
      context.stroke();
      for (const point of points) {
        const value = scoreValue(point);
        if (value === null || (point.ply !== ply && point.mate === null)) continue;
        context.fillStyle = point.mate === null ? "#254e68" : "#8c402c";
        context.beginPath();
        context.arc(x(point.ply), y(value), point.ply === ply ? 4 : 2.5, 0, Math.PI * 2);
        context.fill();
      }
    };
    const observer = new ResizeObserver(draw);
    observer.observe(element);
    return () => observer.disconnect();
  }, [points, ply, largestPly]);

  return <div className="score-chart">
    <p className="muted">Evaluation from White’s perspective</p>
    <canvas ref={canvas} className="score-canvas" role="img" aria-label="Evaluation chart. Select a position below."
      onClick={(event) => {
        const bounds = event.currentTarget.getBoundingClientRect();
        const target = (event.clientX - bounds.left - 6) * largestPly / (bounds.width - 12);
        const closest = points.reduce((best, point) => Math.abs(point.ply - target) < Math.abs(best.ply - target) ? point : best);
        onSelect(closest.ply);
      }} />
    <label className="player-select">Position
      <select value={selected?.ply ?? ""} onChange={(event) => onSelect(Number(event.target.value))}>
        <option value="" disabled>Not evaluated</option>
        {points.map((point) => <option key={point.ply} value={point.ply}>
          {point.ply === 0 ? "Start" : `Half-move ${point.ply}`} · {scoreLabel(point)}
        </option>)}
      </select>
    </label>
  </div>;
}
