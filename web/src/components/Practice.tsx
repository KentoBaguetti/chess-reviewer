import { useEffect, useRef, useState } from "react";
import { api } from "../api";
import { SessionSummary, type SessionResult } from "./SessionSummary";
import type { Feedback, DueOccurrence, PracticeSet, SavedExercise } from "../models";
import { Link } from "../navigation";
import { useResource } from "../resources";
import { formatDueDate, PromptSession } from "./Prompt";
import { DailyPlan, PracticeSetIntro, PracticeSetSession } from "./PracticeSet";
import { Loading, LoadState } from "./States";

export function Practice() {
  const due = useResource(api.due, "practice");
  const saved = useResource(api.exercises, "practice");
  const [selected, setSelected] = useState<SavedExercise>();
  const set = useResource(api.practiceSet, "practice-set");
  const [summary, setSummary] = useState<SessionResult[]>();
  const [activeSet, setActiveSet] = useState<PracticeSet>();
  function start(value: PracticeSet) {
    setSummary(undefined);
    trigger.current = null;
    setActiveSet(value);
  }

  const session = useRef<HTMLDivElement>(null);
  const trigger = useRef<HTMLButtonElement | null>(null);
  const plan = useRef<HTMLElement>(null);
  const wasInSession = useRef(false);
  const inSession = Boolean(selected || activeSet);
  useEffect(() => {
    if (inSession) {
      session.current?.focus({ preventScroll: true });
      session.current?.scrollIntoView({ block: "start" });
    } else if (wasInSession.current && !summary) {
      (trigger.current?.isConnected ? trigger.current : plan.current)?.focus();
      trigger.current = null;
    }
    wasInSession.current = inSession;
  }, [inSession, summary]);

  return <div ref={session} tabIndex={-1} className="practice-view">
    <div hidden={Boolean(activeSet)}>
      <div className="page-heading"><h1>Practice</h1></div>
      <div hidden={Boolean(selected)}>
        {summary && <SessionSummary results={summary} onStart={start} onDismiss={() => { setSummary(undefined); plan.current?.focus(); }} />}
        <section ref={plan} tabIndex={-1} aria-label="Practice options">
          {set.value?.daily && set.value.items.length > 0 && <DailyPlan plan={set.value.daily} profile={set.value.profile} onStart={start} />}
        </section>
        {due.loading ? <Loading text="Loading the practice queue…" /> : <LoadState resource={due}>{({ items }) =>
          <DueSession onFinish={setSummary} key={items.map(({ occurrenceId }) => occurrenceId).join(",")} items={items} onRefresh={due.reload} onRecorded={() => { saved.reload(); set.reload(); }} />
        }</LoadState>}
        <PracticeSetIntro set={set} onStart={start} />
      </div>
      {selected && <SavedPosition key={selected.id} exercise={selected} onBack={() => { setSelected(undefined); set.reload(); }} />}
      <section hidden={Boolean(selected)} className="saved-practice" aria-labelledby="saved-exercises">
        <header className="section-heading"><h2 id="saved-exercises">Saved exercises</h2></header>
        <LoadState resource={saved}>{({ items }) => items.length ? <ul>
          {items.map((exercise) => <li key={exercise.id}>
            <Link href={`/games/${encodeURIComponent(exercise.gameId)}?ply=${exercise.ply}`}>
              {exercise.white} vs. {exercise.black}
            </Link>
            <time dateTime={exercise.dueDate}>Due {formatDueDate(exercise.dueDate)}</time>
            <button type="button" className="secondary" onClick={(event) => { trigger.current = event.currentTarget; setSummary(undefined); setSelected(exercise); }}>Practice now</button>
          </li>)}
        </ul> : <p className="muted">Positions you save during game review appear here.</p>}</LoadState>
      </section>
    </div>
    {activeSet && <PracticeSetSession set={activeSet} onFinish={(results) => {
      setActiveSet(undefined);
      setSummary(results);
      set.reload();
    }} saved={saved.value?.items ?? []}
      onSaved={saved.reload} onBack={() => { setActiveSet(undefined); set.reload(); }} />}
  </div>;
}

function SavedPosition({ exercise, onBack }: { exercise: SavedExercise; onBack: () => void }) {
  const prompt = useResource((signal) => api.prompt(exercise.momentId, signal), exercise.id);
  return <>
    <div className="review-toolbar">
      <button type="button" className="secondary" onClick={onBack}>Back to practice</button>
      <p className="muted">Extra practice keeps your next due date.</p>
    </div>
    <LoadState resource={prompt}>{(value) => <PromptSession focusBoard prompt={value} mode="retry" />}</LoadState>
  </>;
}

function DueSession({ items, onRefresh, onRecorded, onFinish }: { onFinish: (results: SessionResult[]) => void; items: DueOccurrence[]; onRefresh: () => void; onRecorded: () => void }) {
  const [index, setIndex] = useState(0);
  const results = useRef<SessionResult[]>([]);
  const current = items[index];
  if (!current) return <h2 className="due-status">No exercises due</h2>;
  return <>
    <div className="review-toolbar">
      <p aria-live="polite">Scheduled review {index + 1} of {items.length}</p>
      <span className="muted">Due {formatDueDate(current.dueDate)}</span>
    </div>
    <DuePosition key={current.occurrenceId} occurrence={current} focusBoard={index > 0} onNext={(feedback) => {
      results.current.push({ promptId: current.promptId, theme: feedback.classification?.themes[0] ?? null, feedback });
      setIndex(index + 1);
      if (index === items.length - 1) onFinish(results.current);
    }} onRefresh={onRefresh} onRecorded={onRecorded} last={index === items.length - 1} />
  </>;
}

function DuePosition({ occurrence, focusBoard, onNext, onRefresh, onRecorded, last }: {
  occurrence: DueOccurrence; focusBoard: boolean; onNext: (feedback: Feedback) => void; onRefresh: () => void; onRecorded: () => void; last: boolean;
}) {
  const prompt = useResource((signal) => api.prompt(occurrence.promptId, signal), occurrence.occurrenceId);
  const [recorded, setRecorded] = useState<Feedback>();
  return <LoadState resource={prompt}>{(value) =>
    <PromptSession focusBoard={focusBoard} prompt={value} mode="scheduled" dueOccurrenceId={occurrence.occurrenceId} onStale={onRefresh} onFeedback={(feedback, mode) => {
      if (mode === "scheduled" && feedback.nextDueDate) {
        setRecorded(feedback);
        onRecorded();
      }
    }}>{() => recorded && <button className="primary" type="button" onClick={() => onNext(recorded)}>
      {last ? "Finish practice" : "Next exercise"}
    </button>}</PromptSession>
  }</LoadState>;
}
