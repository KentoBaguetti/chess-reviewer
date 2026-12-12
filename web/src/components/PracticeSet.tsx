import { useRef, useState } from "react";
import { api } from "../api";
import { ApiError } from "../errors";
import type { SessionResult } from "./SessionSummary";
import type { Feedback, Exercise, PracticeSet, PracticeSetItem, SavedExercise } from "../models";
import { Link } from "../navigation";
import { useResource, type Resource } from "../resources";
import { formatDueDate, PromptSession } from "./Prompt";
import { EmptyState, ErrorNotice, LoadState } from "./States";

export function PracticeSetIntro({ set, onStart }: { set: Resource<PracticeSet>; onStart: (set: PracticeSet) => void }) {
  return <section className="saved-practice" aria-label="Extra practice">
    <LoadState resource={set}>{(value) => value.items.length > 0 ? <>
      <header className="section-heading"><h2>{value.daily ? "Extra practice" : "Your practice set"}</h2></header>
      <p>{value.focus
        ? <><strong>{value.focus}</strong> came up in {value.focusGames} of your recent games. These exercises start with that theme.</>
        : "Revisit turning points from recent games, including positions you’ve already tried."}</p>
      <div className="action-row">
        <button type="button" className={value.daily ? "secondary" : "primary"} onClick={() => onStart({ ...value, daily: undefined })}>Start practice set</button>
        <span className="muted">{value.items.length} {value.items.length === 1 ? "position" : "positions"}</span>
      </div>
    </> : <p className="muted">Analyze a game in <Link href="/games">Games</Link> to build a practice set from its turning points.</p>}</LoadState>
  </section>;
}

export function DailyPlan({ plan, onStart, profile }: { profile?: PracticeSet["profile"]; plan: NonNullable<PracticeSet["daily"]>; onStart: (set: PracticeSet) => void }) {
  const counts = new Map<string, number>();
  for (const item of plan.items) {
    const theme = item.theme ?? "Mixed turning points";
    counts.set(theme, (counts.get(theme) ?? 0) + 1);
  }
  const top = profile?.rows.find((row) => counts.has(row.theme) && row.games >= 2);
  const total = plan.completed + plan.items.length;
  return <section className="daily-plan">
    <header className="section-heading"><h2>Today’s plan</h2>{total > 0 && <span>{plan.completed} of {total} complete</span>}</header>
    {plan.items.length ? <>
      <progress aria-label="Daily practice completion" max={total} value={plan.completed} />
      <p>{top ? <><strong>{top.theme}</strong> appeared in {top.games} of your last {profile?.games} analyzed games.</> : "Practice turning points from your recent games."} You can pause and resume today.</p>
      <div className="plan-themes">{Array.from(counts, ([name, count]) =>
        <span key={name}><strong>{count}</strong> {name}</span>)}</div>
      <div className="action-row">
        <button className="primary" type="button" onClick={() => onStart({ focus: null, focusGames: 0, items: plan.items, daily: plan })}>
          {plan.completed ? "Continue daily plan" : "Start daily plan"}
        </button>
        <Link href="/progress">See weakness profile</Link>
      </div>
    </> : <p>{plan.completed ? "Daily practice complete. Come back tomorrow for a new plan." : "These positions are already scheduled for review."}</p>}
  </section>;
}

export function PracticeSetSession({ set, saved, onSaved, onBack, onFinish }: {
  onFinish: (results: SessionResult[]) => void;
  set: PracticeSet;
  saved: SavedExercise[];
  onSaved: () => void;
  onBack: () => void;
}) {
  const first = useRef(new Map<string, Feedback>());
  const [index, setIndex] = useState(0);
  const [saving, setSaving] = useState(false);
  const item = set.items[index];
  const last = index === set.items.length - 1;
  return <>
    <button className="back-link text-button" type="button" disabled={saving} onClick={onBack}>
      <span aria-hidden="true">‹</span> Back to practice
    </button>
    <div className="page-heading"><h1>{set.daily ? "Today’s plan" : "Your practice set"}</h1></div>
    <div className="review-toolbar"><span aria-live="polite">Position {index + 1} of {set.items.length}</span></div>
    <PracticeSetPosition key={item.promptId} item={item} saved={saved.find((exercise) => exercise.momentId === item.promptId)}
      saving={saving} onSaving={setSaving} onSaved={onSaved} onFeedback={(feedback) => {
        if (!first.current.has(item.promptId) || first.current.get(item.promptId)?.verdict === "ungraded") {
          first.current.set(item.promptId, feedback);
        }
      }} onNext={() => {
        if (last) onFinish(set.items.map((entry) => ({ ...entry, feedback: first.current.get(entry.promptId) })));
        else setIndex(index + 1);
      }} last={last} />
  </>;
}

function PracticeSetPosition({ item, saved, saving, onSaving, onSaved, onNext, onFeedback, last }: {
  onFeedback: (feedback: Feedback) => void;
  item: PracticeSetItem;
  saved?: SavedExercise;
  saving: boolean;
  onSaving: (saving: boolean) => void;
  onSaved: () => void;
  onNext: () => void;
  last: boolean;
}) {
  const prompt = useResource((signal) => api.prompt(item.promptId, signal), item.promptId);
  const [savedHere, setSavedHere] = useState<Exercise>();
  const [error, setError] = useState<unknown>();
  const exercise = savedHere ?? saved;

  async function save() {
    onSaving(true);
    setError(undefined);
    try {
      setSavedHere(await api.saveExercise(item.promptId));
      onSaved();
    } catch (problem) {
      setError(problem);
    } finally {
      onSaving(false);
    }
  }

  if (prompt.error instanceof ApiError && prompt.error.status === 404) {
    return <EmptyState title="Position unavailable">
      <p>This position may have changed after its game was analyzed again.</p>
      <button className="primary" type="button" onClick={onNext}>{last ? "Finish practice set" : "Skip position"}</button>
    </EmptyState>;
  }

  return <LoadState resource={prompt}>{(value) => <PromptSession focusBoard prompt={value} mode="retry" onFeedback={onFeedback}>{(feedback) =>
    <div className="moment-actions">
      {feedback && <p className="muted">{item.theme ? <>Practice theme · {item.theme}</> : "A turning point from one of your recent games."}</p>}
      <div className="action-row">
        <button type="button" className="secondary" disabled={saving || Boolean(exercise)} onClick={() => { void save(); }}>
          {exercise ? "Saved to practice" : saving ? "Saving…" : "Save to practice"}
        </button>
        {feedback && <button type="button" className="primary" disabled={saving} onClick={onNext}>
          {last ? "Finish practice set" : "Next position"}
        </button>}
        {!feedback && <button type="button" className="text-button" disabled={saving} onClick={onNext}>
          {last ? "Finish practice set" : "Skip position"}
        </button>}
      </div>
      {exercise && <p className="muted" role="status">Due <time dateTime={exercise.dueDate}>{formatDueDate(exercise.dueDate)}</time></p>}
      {error !== undefined && <ErrorNotice error={error} />}
    </div>
  }</PromptSession>}</LoadState>;
}
