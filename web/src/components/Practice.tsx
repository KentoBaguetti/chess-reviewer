import { useState } from "react";
import { api } from "../api";
import type { DueOccurrence, PracticeSet, SavedExercise } from "../models";
import { Link } from "../navigation";
import { useResource } from "../resources";
import { formatDueDate, PromptSession } from "./Prompt";
import { PracticeSetIntro, PracticeSetSession } from "./PracticeSet";
import { EmptyState, Loading, LoadState } from "./States";

export function Practice() {
  const due = useResource(api.due, "practice");
  const saved = useResource(api.exercises, "practice");
  const [selected, setSelected] = useState<SavedExercise>();
  const [activeSet, setActiveSet] = useState<PracticeSet>();

  return <>
    <div hidden={Boolean(activeSet)}>
      <div className="page-heading"><h1>Practice</h1></div>
      <div hidden={Boolean(selected)}>
        {due.loading ? <Loading text="Loading the practice queue…" /> : <LoadState resource={due}>{({ items }) =>
          <DueSession key={items.map(({ occurrenceId }) => occurrenceId).join(",")} items={items} onRefresh={due.reload} onRecorded={saved.reload} />
        }</LoadState>}
        <PracticeSetIntro onStart={setActiveSet} />
      </div>
      {selected && <SavedPosition key={selected.id} exercise={selected} onBack={() => setSelected(undefined)} />}
      <section className="saved-practice" aria-labelledby="saved-exercises">
        <header className="section-heading"><h2 id="saved-exercises">Saved exercises</h2></header>
        <LoadState resource={saved}>{({ items }) => items.length ? <ul>
          {items.map((exercise) => <li key={exercise.id}>
            <Link href={`/games/${encodeURIComponent(exercise.gameId)}?ply=${exercise.ply}`}>
              {exercise.white} vs. {exercise.black}
            </Link>
            <time dateTime={exercise.dueDate}>Due {formatDueDate(exercise.dueDate)}</time>
            <button type="button" className="secondary" onClick={() => setSelected(exercise)}>Practice now</button>
          </li>)}
        </ul> : <p className="muted">Positions you save during game review appear here.</p>}</LoadState>
      </section>
    </div>
    {activeSet && <PracticeSetSession set={activeSet} saved={saved.value?.items ?? []}
      onSaved={saved.reload} onBack={() => setActiveSet(undefined)} />}
  </>;
}

function SavedPosition({ exercise, onBack }: { exercise: SavedExercise; onBack: () => void }) {
  const prompt = useResource((signal) => api.prompt(exercise.momentId, signal), exercise.id);
  return <>
    <div className="review-toolbar">
      <button type="button" className="secondary" onClick={onBack}>Back to due queue</button>
      <p className="muted">Extra practice keeps your next due date.</p>
    </div>
    <LoadState resource={prompt}>{(value) => <PromptSession prompt={value} mode="retry" />}</LoadState>
  </>;
}

function DueSession({ items, onRefresh, onRecorded }: { items: DueOccurrence[]; onRefresh: () => void; onRecorded: () => void }) {
  const [index, setIndex] = useState(0);
  const current = items[index];
  if (!current) return <EmptyState title="No exercises due">
    <p>{items.length ? "You’ve finished the positions due today." : "Upcoming positions are listed under Saved exercises."}</p>
    <Link href="/games" className="text-button">Go to games</Link>
  </EmptyState>;
  return <>
    <div className="review-toolbar">
      <p aria-live="polite">{items.length - index} {items.length - index === 1 ? "exercise" : "exercises"} in this session</p>
      <span className="muted">Due {formatDueDate(current.dueDate)}</span>
    </div>
    <DuePosition key={current.occurrenceId} occurrence={current} onNext={() => setIndex(index + 1)} onRefresh={onRefresh} onRecorded={onRecorded} last={index === items.length - 1} />
  </>;
}

function DuePosition({ occurrence, onNext, onRefresh, onRecorded, last }: {
  occurrence: DueOccurrence; onNext: () => void; onRefresh: () => void; onRecorded: () => void; last: boolean;
}) {
  const prompt = useResource((signal) => api.prompt(occurrence.promptId, signal), occurrence.occurrenceId);
  const [recorded, setRecorded] = useState(false);
  return <LoadState resource={prompt}>{(value) =>
    <PromptSession prompt={value} mode="scheduled" dueOccurrenceId={occurrence.occurrenceId} onStale={onRefresh} onFeedback={(feedback, mode) => {
      if (mode === "scheduled" && feedback.nextDueDate) {
        setRecorded(true);
        onRecorded();
      }
    }}>{() => recorded && <button className="primary" type="button" onClick={onNext}>
      {last ? "Finish practice" : "Next exercise"}
    </button>}</PromptSession>
  }</LoadState>;
}
