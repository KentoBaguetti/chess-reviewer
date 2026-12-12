import { useEffect, useRef } from "react";
import type { Feedback, PracticeSet, PracticeSetItem } from "../models";

export type SessionResult = PracticeSetItem & { feedback?: Feedback };

export function SessionSummary({ results, onStart, onDismiss }: {
  results: SessionResult[];
  onStart: (set: PracticeSet) => void;
  onDismiss: () => void;
}) {
  const section = useRef<HTMLElement>(null);
  useEffect(() => {
    section.current?.focus();
  }, [results]);
  const graded = results.filter(({ feedback }) => feedback && feedback.verdict !== "ungraded");
  const mistakes = graded.filter(({ feedback }) => feedback?.verdict === "incorrect").length;
  const reveals = graded.filter(({ feedback }) => feedback?.verdict === "revealed").length;
  const retry = graded.filter(({ feedback: f }) => f?.verdict !== "correct" || f.assisted || f.drill?.undoCount);
  const assisted = retry.length - mistakes - reveals;
  const correct = graded.length - retry.length;
  const skipped = results.filter((result) => !result.feedback).length;
  const ungraded = results.length - graded.length - skipped;
  const themes = [...new Set(retry.map(({ theme, feedback }) => theme || feedback?.classification?.themes[0]).filter(Boolean))];
  return <section className="session-summary" tabIndex={-1} ref={section} aria-label="Session summary">
    <header className="section-heading"><h2>Session summary</h2>
      <button type="button" className="text-button" onClick={onDismiss}>Dismiss</button>
    </header>
    <p>{graded.length ? <><strong>{Math.round(100 * correct / graded.length)}%</strong> first try · {correct} of {graded.length} solved without help</> : "No graded attempts"}</p>
    <p>{mistakes} incorrect · {reveals} revealed · {assisted} assisted · {skipped} skipped{ungraded > 0 && ` · ${ungraded} ungraded`}</p>
    {retry.length ? <>
      <p>Try again without hints{themes.length ? ` on ${themes.join(", ")}` : ""}. Your schedule stays the same.</p>
      <button className="secondary" type="button" onClick={() => onStart({
        focus: null, focusGames: 0, items: retry.map(({ promptId, theme }) => ({ promptId, theme })),
      })}>Retry {retry.length} {retry.length === 1 ? "position" : "positions"}</button>
    </> : <p>{skipped || ungraded ? "Return to the remaining positions when you’re ready." : "Try a different theme or review a new game."}</p>}
  </section>;
}
