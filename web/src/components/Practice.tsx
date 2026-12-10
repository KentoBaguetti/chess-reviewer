import { useState } from "react";
import { api } from "../api";
import type { DueOccurrence } from "../models";
import { Link } from "../navigation";
import { useResource } from "../resources";
import { formatDueDate, PromptSession } from "./Prompt";
import { EmptyState, Loading, LoadState } from "./States";

export function Practice() {
  const due = useResource(api.due, "practice");
  return <>
    <div className="page-heading"><h1>Practice</h1></div>
    {due.loading ? <Loading text="Loading the practice queue…" /> : <LoadState resource={due}>{({ items }) =>
      <DueSession key={items.map(({ occurrenceId }) => occurrenceId).join(",")} items={items} onRefresh={due.reload} />
    }</LoadState>}
  </>;
}

function DueSession({ items, onRefresh }: { items: DueOccurrence[]; onRefresh: () => void }) {
  const [index, setIndex] = useState(0);
  const current = items[index];
  if (!current) return <EmptyState title="No exercises due">
    <p>{items.length ? "You’ve finished the positions due today." : "Save positions during game review to practice them here."}</p>
    <Link href="/games" className="text-button">Go to games</Link>
  </EmptyState>;
  return <>
    <div className="review-toolbar">
      <p aria-live="polite">{items.length - index} {items.length - index === 1 ? "exercise" : "exercises"} in this session</p>
      <span className="muted">Due {formatDueDate(current.dueDate)}</span>
    </div>
    <DuePosition key={current.occurrenceId} occurrence={current} onNext={() => setIndex(index + 1)} onRefresh={onRefresh} last={index === items.length - 1} />
  </>;
}

function DuePosition({ occurrence, onNext, onRefresh, last }: { occurrence: DueOccurrence; onNext: () => void; onRefresh: () => void; last: boolean }) {
  const prompt = useResource((signal) => api.prompt(occurrence.promptId, signal), occurrence.occurrenceId);
  const [recorded, setRecorded] = useState(false);
  return <LoadState resource={prompt}>{(value) =>
    <PromptSession prompt={value} mode="scheduled" dueOccurrenceId={occurrence.occurrenceId} onStale={onRefresh} onFeedback={(feedback, mode) => {
      if (mode === "scheduled" && feedback.nextDueDate) setRecorded(true);
    }}>{() => recorded && <button className="primary" type="button" onClick={onNext}>
      {last ? "Finish practice" : "Next exercise"}
    </button>}</PromptSession>
  }</LoadState>;
}
