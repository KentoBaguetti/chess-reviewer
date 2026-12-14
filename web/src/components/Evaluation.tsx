import { useState } from "react";
import type { ReactNode } from "react";
import { api } from "../api";
import { ApiError } from "../errors";
import { barLabel, scoreLabel, whiteShare } from "../evaluation";
import type { Analysis, Color, Game, ScorePoint } from "../models";
import { Link } from "../navigation";
import { useResource } from "../resources";
import type { Resource } from "../resources";
import { activeJob, JobStatus, useJob } from "./Jobs";
import { ErrorNotice, Loading } from "./States";

import "./Evaluation.css";

interface GraphNavigation {
  ply: number;
  onSelect: (ply: number) => void;
}

interface PanelProps extends GraphNavigation {
  game: Game;
  analysis?: Resource<Analysis | undefined>;
  onToggle: (visible: boolean) => void;
}

export function AnalysisPanel({ game, ply, onSelect, analysis, onToggle }: PanelProps) {
  const recent = useResource(api.jobs, game.id);
  const [id, setId] = useState<string>();
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<unknown>();
  const initial = recent.value?.items.find((job) => job.kind === "analysis" && job.gameId === game.id);
  const job = useJob(id ?? initial?.id);
  const now = job.value ?? (id ? undefined : initial);
  const running = activeJob(now);
  const reviewPath = `/games/${encodeURIComponent(game.id)}/review`;

  async function start() {
    setPending(true);
    setError(undefined);
    try {
      const { jobId } = await api.startAnalysis(game.id);
      onToggle(false);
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
          <Link className="primary" href={reviewPath + "?view=game"}>Open review</Link>
          {game.reviewStatus !== "complete" && <Link className="secondary" href={reviewPath}>Practice first</Link>}
          <button className="secondary" type="button" aria-expanded={!!analysis} onClick={() => onToggle(!analysis)}>
            {analysis ? "Hide evaluation" : "Show evaluation"}
          </button>
        </>}
      </div>
      {!game.playerColor && <p className="muted">Choose which color you played to analyze your decisions.</p>}
      {now && <JobStatus job={now} pending={pending} onCancel={() => { void cancel(); }} />}
      {error !== undefined && <ErrorNotice error={error} />}
      {job.error !== undefined && <ErrorNotice error={job.error} retry={job.reload} />}
      {analysis && <GameGraph analysis={analysis} ply={ply} onSelect={onSelect} />}
    </div>
  </section>;
}

function GameGraph({ analysis, ply, onSelect }: GraphNavigation & { analysis: Resource<Analysis | undefined> }) {
  if (analysis.error) {
    return analysis.error instanceof ApiError && analysis.error.status === 404
      ? <p className="muted">Evaluation will appear after analysis completes.</p>
      : <ErrorNotice error={analysis.error} retry={analysis.reload} />;
  }
  if (!analysis.value) return <Loading text="Loading evaluation…" />;
  return <EvaluationGraph points={analysis.value.points} ply={ply} onSelect={onSelect} />;
}

export function EvaluatedBoard({ children, point, orientation }: {
  children: ReactNode; point: ScorePoint | undefined; orientation: Color;
}) {
  const share = point ? whiteShare(point) : null;
  const label = point ? scoreLabel(point) : "Score unavailable";
  const side = share === null ? "unknown" : share >= .5 ? "white" : "black";
  const description = point?.mate != null || share === null ? label : `${label} from White’s perspective`;
  return <div className="evaluated-board">
    <div className="evaluation-bar" role="img" aria-label={`Evaluation: ${description}`} title={description}
      data-side={side} data-orientation={orientation}>
      {share !== null && <div className="evaluation-white" style={{ height: `${share * 100}%` }} />}
      <span>{point ? barLabel(point) : "—"}</span>
    </div>
    {children}
  </div>;
}

// Place each sample at the center of its own column, leaving gaps for
// unavailable scores rather than drawing an invented move between them.
export function EvaluationGraph({ points, ply, onSelect, compact }: GraphNavigation & { points: ScorePoint[]; compact?: boolean }) {
  if (!points.length) return <p className="muted">This game has no evaluated positions.</p>;
  const columns = points[points.length - 1].ply + 1;
  const selected = points.find((point) => point.ply === ply);
  const value = selected ? whiteShare(selected) : null;
  const regions: { start: number; path: string }[] = [];
  let start = 0;
  let line = "";
  for (const [i, point] of points.entries()) {
    const share = whiteShare(point);
    if (share === null) continue;
    const y = 100 - share * 100;
    if (!line) {
      start = point.ply;
      line = `M${start} ${y}`;
    }
    line += ` L${point.ply + .5} ${y}`;
    const next = points[i + 1];
    if (!next || next.ply !== point.ply + 1 || whiteShare(next) === null) {
      regions.push({ start, path: line + ` H${point.ply + 1}` });
      line = "";
    }
  }

  return <div className="score-chart">
    {!compact && <p className="muted">Evaluation from White’s perspective</p>}
    <div className="score-canvas" role="img" aria-label="Evaluation chart. Select a position below."
      onClick={(event) => {
        const bounds = event.currentTarget.getBoundingClientRect();
        const target = Math.min(columns - 1, Math.floor((event.clientX - bounds.left) * columns / bounds.width));
        onSelect(Math.max(0, target));
      }}>
      <svg viewBox={`0 0 ${columns} 100`} preserveAspectRatio="none">
        {regions.map(({ path, start }) => <g key={start}>
          <path d={`${path} V0 H${start} Z`} fill="#191f26" />
          <path d={`${path} V100 H${start} Z`} fill="white" />
        </g>)}
        <path d={`M0 50 H${columns}`} stroke="#82919d" strokeDasharray="4 4" vectorEffect="non-scaling-stroke" />
      </svg>
      {ply >= 0 && ply < columns && <span className="score-cursor" style={{ left: `calc(${(ply + .5) * 100 / columns}% - 1.5px)` }}>
        {value !== null && <i style={{ top: `${100 - value * 100}%` }} />}
      </span>}
    </div>
    <label className="player-select">{compact ? "White’s score" : "Position"}
      <select value={selected?.ply ?? ""} onChange={(event) => onSelect(Number(event.target.value))}>
        <option value="" disabled>Not evaluated</option>
        {points.map((point) => <option key={point.ply} value={point.ply}>
          {point.ply === 0 ? "Start" : `Half-move ${point.ply}`} · {scoreLabel(point)}
        </option>)}
      </select>
    </label>
  </div>;
}
