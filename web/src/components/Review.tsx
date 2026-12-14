import { useState } from "react";
import { api } from "../api";
import type { Exercise, Moment, Review as ReviewData } from "../models";
import { Link } from "../navigation";
import { useResource } from "../resources";
import { formatDueDate, PromptSession } from "./Prompt";
import { ReviewSummary } from "./ReviewSummary";
import { ErrorNotice, LoadState } from "./States";

type MomentUpdate = Pick<Moment, "id"> & Partial<Moment>;

export function Review({ gameId }: { gameId: string }) {
  const review = useResource((signal) => api.review(gameId, signal), gameId);
  return <>
    <Link className="back-link" href={`/games/${encodeURIComponent(gameId)}`}><span aria-hidden="true">‹</span> Game replay</Link>
    <div className="page-heading"><h1>Game review</h1></div>
    <LoadState resource={review}>{(result) => <ReviewSession key={gameId} review={result} />}</LoadState>
  </>;
}

function ReviewSession({ review }: { review: ReviewData }) {
  const [state, setState] = useState(review);
  const [index, setIndex] = useState(Math.max(0, review.moments.findIndex((moment) => !moment.addressed)));
  const [advanced, setAdvanced] = useState(false);
  const [showPositions, setShowPositions] = useState(() => {
    const view = new URLSearchParams(location.search).get("view");
    return view === "positions" || (!review.complete && view !== "game");
  });
  const [finishing, setFinishing] = useState(false);
  const [updating, setUpdating] = useState(false);
  const [error, setError] = useState<unknown>();
  const current = state.moments[index];
  const remaining = state.moments.filter((moment) => !moment.addressed).length;
  const pending = updating || finishing;
  const showSummary = !state.moments.length || !showPositions;

  function switchView(positions: boolean) {
    const url = new URL(location.href);
    url.searchParams.set("view", positions ? "positions" : "game");
    url.searchParams.delete("ply");
    window.history.replaceState(null, "", url);
    setAdvanced(true);
    setShowPositions(positions);
  }

  function updateMoment(moment: MomentUpdate) {
    setState((previous) => ({
      ...previous,
      moments: previous.moments.map((item) => item.id === moment.id ? { ...item, ...moment } : item),
    }));
  }

  async function finish() {
    setError(undefined);
    setFinishing(true);
    try {
      setState(await api.finishReview(review.gameId));
      switchView(false);
    } catch (problem) {
      setError(problem);
    } finally {
      setFinishing(false);
    }
  }

  return <>
    <div className="review-toolbar game-review-toolbar">
      {!showSummary && <label className="player-select">Position
        <select value={index} disabled={pending} onChange={(event) => { setAdvanced(true); setIndex(Number(event.target.value)); }}>
          {state.moments.map((moment, position) =>
            <option value={position} key={moment.id}>{position + 1} of {state.moments.length}{moment.addressed ? " · Reviewed" : ""}</option>)}
        </select>
      </label>}
      <div className="action-row">
        {showSummary ? current && <button type="button" className="secondary" disabled={pending}
          onClick={() => switchView(true)}>
          {state.complete || !remaining ? "Review positions" : `Practice positions (${remaining} left)`}
        </button> : !state.complete && remaining === 0 ?
          <button type="button" className="primary" disabled={pending} onClick={() => void finish()}>
            {finishing ? "Finishing…" : "Finish review"}
          </button> :
          <button type="button" className="primary" disabled={pending} onClick={() => switchView(false)}>
            {state.complete ? "Show summary" : "View game review"}
          </button>}
      </div>
    </div>
    {error !== undefined && <ErrorNotice error={error} />}
    {showSummary ? <ReviewSummary gameId={state.gameId} reveal={!state.complete && !!current} /> :
      <ReviewPosition focusBoard={advanced} key={current.id} moment={current} onChange={updateMoment} pending={pending} onPending={setUpdating}
      onNext={index + 1 < state.moments.length ? () => { setAdvanced(true); setIndex(index + 1); } : undefined} />}
  </>;
}

interface ReviewPositionProps {
  focusBoard: boolean;
  moment: Moment;
  onChange: (moment: MomentUpdate) => void;
  onNext?: () => void;
  pending: boolean;
  onPending: (pending: boolean) => void;
}

function ReviewPosition(props: ReviewPositionProps) {
  const { moment, onChange } = props;
  const prompt = useResource((signal) => api.prompt(moment.promptId, signal), moment.promptId);
  const [previous] = useState(moment.attemptId ?? undefined);

  return <LoadState resource={prompt}>{(value) =>
    <PromptSession focusBoard={props.focusBoard} prompt={value} mode="review" previousAttemptId={previous} onFeedback={(feedback, mode) => {
      if (mode === "review") onChange({ id: moment.id, addressed: true, attemptId: feedback.attemptId });
    }}>{(feedback) => <MomentActions {...props} revealed={Boolean(feedback)} suggestions={feedback?.classification?.themes} />}</PromptSession>
  }</LoadState>;
}

function MomentActions({ moment, revealed, suggestions, onChange, onNext, pending, onPending }: ReviewPositionProps & { revealed: boolean; suggestions?: string[] }) {
  const [theme, setTheme] = useState(moment.theme ?? "");
  const [reason, setReason] = useState(moment.skipReason ?? "");
  const [error, setError] = useState<unknown>();
  const [exercise, setExercise] = useState<Exercise>();

  async function change(data: { theme?: string; useful?: boolean; skipReason?: string }) {
    onPending(true);
    setError(undefined);
    try {
      onChange(await api.labelMoment(moment.id, data));
    } catch (problem) {
      setError(problem);
    } finally {
      onPending(false);
    }
  }

  async function save() {
    onPending(true);
    setError(undefined);
    try {
      const saved = await api.saveExercise(moment.id);
      setExercise(saved);
      onChange({ id: moment.id, exerciseId: saved.id });
    } catch (problem) {
      setError(problem);
    } finally {
      onPending(false);
    }
  }

  return <div className="moment-actions">
    {revealed && <>
      {Boolean(suggestions?.length) && <div className="action-row">
        <span className="muted">Confirm a theme or enter your own</span>
        {suggestions?.map((label) => <button key={label} type="button" className="secondary"
          disabled={pending || moment.theme === label} onClick={() => { setTheme(label); void change({ theme: label }); }}>
          {moment.theme === label ? "Confirmed" : "Confirm"} · {label}
        </button>)}
      </div>}
      <div className="action-row">
        <label className="player-select">Theme
          <input value={theme} placeholder="e.g. Hung material" maxLength={80}
            onChange={(event) => setTheme(event.target.value)} />
        </label>
        <button type="button" className="secondary" disabled={pending || theme.trim() === (moment.theme ?? "")}
          onClick={() => { void change({ theme: theme.trim() }); }}>Save theme</button>
      </div>
      <div className="action-row">
        <span className="muted">Was this worth retrying?</span>
        <button type="button" className="secondary toggle" aria-pressed={moment.useful === true} disabled={pending}
          onClick={() => { void change({ useful: true }); }}>Yes</button>
        <button type="button" className="secondary toggle" aria-pressed={moment.useful === false} disabled={pending}
          onClick={() => { void change({ useful: false }); }}>No</button>
      </div>
    </>}
    {!moment.addressed && <details><summary>Skip position</summary>
      <div className="action-row">
        <label className="player-select">Reason
          <input value={reason} onChange={(event) => setReason(event.target.value)} maxLength={120} />
        </label>
        <button type="button" className="secondary" disabled={pending || !reason.trim()} onClick={() => { void change({ skipReason: reason.trim() }); }}>
          Confirm skip
        </button>
      </div>
    </details>}
    {moment.skipReason && <p className="muted">Skipped · {moment.skipReason}</p>}
    <div className="action-row">
      <button type="button" className="primary" disabled={pending || Boolean(exercise ?? moment.exerciseId)}
        onClick={() => { void save(); }}>{exercise || moment.exerciseId ? "Saved to practice" : "Save to practice"}</button>
      {onNext && <button type="button" className="secondary" disabled={pending} onClick={onNext}>Next position</button>}
    </div>
    {exercise && <p className="muted" role="status">Due {formatDueDate(exercise.dueDate)}. <Link href="/practice">View saved exercises</Link></p>}
    {error !== undefined && <ErrorNotice error={error} />}
  </div>;
}
