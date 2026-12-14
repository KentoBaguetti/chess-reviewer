import { useState, type ReactNode } from "react";
import { variationPositions } from "../chess";
import type { Color, Feedback, Prompt } from "../models";
import { Link } from "../navigation";
import { Board } from "./Board";
import { playHref } from "./Play";
import { ErrorNotice, Loading } from "./States";
import { usePromptSession, type SessionOptions } from "./usePromptSession";

const verdicts: Record<Feedback["verdict"], string> = {
  correct: "Correct",
  incorrect: "Try another approach",
  revealed: "Answer revealed",
  ungraded: "This move could not be graded",
};

interface PromptSessionProps extends SessionOptions {
  focusBoard?: boolean;
  children?: (feedback?: Feedback) => ReactNode;
}

export function PromptSession(props: PromptSessionProps) {
  const { prompt, focusBoard, children } = props;
  const session = usePromptSession(props);
  const { attemptMode, feedback, drill, playedMove, pending, locked } = session;
  if (session.loadingPast) return <Loading text="Loading your answer…" />;

  const basePosition = drill?.fen ?? prompt.fen;
  const playedPosition = playedMove && variationPositions(basePosition, [playedMove])[1];
  const positionPly = (drill?.line.length ?? 0) + (playedPosition ? 1 : 0);

  return <div className="prompt-session">
    <div className="prompt-board">
      <header className="section-heading">
        <h2>{drill ? "Play it out" : attemptMode === "retry" ? "Practice retry" : "Find your move"}</h2>
        <span>{drill && pending && playedMove ? "Stockfish to move" : `${prompt.side === "white" ? "White" : "Black"}${feedback ? "" : " to move"}`}</span>
      </header>
      {drill && <div className="drill-goal">
        <strong>{drill.goal.kind === "mate" ? `Deliver mate in ${drill.goal.moves} moves` : `Play ${drill.goal.moves} strong moves`}</strong>
        {!feedback && <span>Move {Math.floor(drill.line.length / 2) + 1} of {drill.goal.moves}</span>}
      </div>}
      <Board showHints={attemptMode !== "scheduled"} focusOnMount={focusBoard} fen={playedPosition || basePosition} orientation={prompt.side}
        lastMove={playedPosition ? playedMove : drill?.line.at(-1)?.uci} ply={positionPly}
        onMove={feedback ? undefined : (move) => session.play("move", move)} busy={locked} />
      {drill && drill.line.length > 0 && <p className="drill-line" aria-label="Moves played">
        {drill.line.map(({ san }) => san).join(" · ")}
      </p>}
      {!feedback && session.scheduledAssisted && attemptMode === "scheduled" && <p className="due-note">
        An undo counts as help for this scheduled attempt.
      </p>}
      <div className="action-row prompt-controls">
        {!feedback && !drill && prompt.actions.includes("play_out") &&
          <button type="button" className="primary" disabled={locked} onClick={session.startDrill}>Play it out</button>}
        {!feedback && !drill && !locked &&
          <Link className="secondary" href={playHref({ promptId: prompt.id })}>Play vs. Stockfish</Link>}
        {!feedback && prompt.actions.includes("reveal") &&
          <button type="button" className="secondary" disabled={locked} onClick={() => session.play("reveal")}>Reveal answer</button>}
        {session.canUndo &&
          <button type="button" className="secondary" disabled={locked} onClick={() => session.undo()}>Undo last turn</button>}
        {!feedback && drill && <button type="button" className="text-button" disabled={pending || session.stale}
          onClick={session.backToSingleMove}>Back to single move</button>}
        {feedback && <button type="button" className="secondary" disabled={locked} onClick={session.retryPosition}>
          {feedback.verdict === "ungraded" ? "Try a different move" : "Retry position"}
        </button>}
        {session.canRestoreGrade && <button type="button" className="text-button" disabled={pending}
          onClick={session.restoreGrade}>Back to graded attempt</button>}
        {pending && <span className="muted" role="status">{drill ? "Stockfish is checking the continuation…" : playedMove ? "Checking your move…" : "Loading…"}</span>}
      </div>
      {session.priorError !== undefined && <ErrorNotice error={session.priorError} retry={session.reloadAnswer} />}
      {session.submittingError !== undefined && <ErrorNotice error={session.submittingError}
        retry={session.retrySubmission} retryLabel={session.stale ? "Refresh practice queue" : undefined} />}
      {session.blockedRetryId && <div className="action-row prompt-controls">
        <button type="button" className="secondary" disabled={locked} onClick={session.resumeBlockingRetry}>Resume existing retry</button>
        <button type="button" className="secondary" disabled={locked} onClick={() => session.undo(session.blockedRetryId)}>Discard retry and undo</button>
      </div>}
      {children?.(feedback)}
    </div>
    {feedback && <FeedbackPanel key={feedback.attemptId} feedback={feedback} prompt={prompt} />}
  </div>;
}

function FeedbackPanel({ feedback, prompt }: { feedback: Feedback; prompt: Prompt }) {
  let verdict = verdicts[feedback.verdict];
  if (feedback.verdict === "correct") {
    if (feedback.assisted || feedback.drill?.undoCount) verdict = "Solved with undo";
    else if (feedback.nextDueDate) verdict = "Correct on the first try";
  } else if (feedback.verdict === "incorrect" && feedback.nextDueDate) {
    verdict = "Missed on the first try";
  }
  return <section className="feedback-panel" aria-label="Attempt feedback" role="region">
    <div className={`verdict verdict-${feedback.verdict}`} role="status">{verdict}</div>
    {feedback.classification && <p className={`diagnosis diagnosis-${feedback.classification.severity.toLowerCase()}`}>
      <strong>Original move · {feedback.classification.severity}{feedback.classification.miss && " · Miss"}</strong>
      <b>{feedback.classification.themes.join(" · ") || "Unclassified"}</b>
      <span>Expected score loss · {Math.round(feedback.classification.loss * 1000) / 10} percentage points</span>
    </p>}
    <p>{feedback.explanation}</p>
    {feedback.nextDueDate && <p className="due-note">Next due <time dateTime={feedback.nextDueDate}>{formatDueDate(feedback.nextDueDate)}</time></p>}
    {feedback.drill && feedback.drill.line.length > 0 && <p className="drill-line">
      <strong>Your continuation</strong> {feedback.drill.line.map(({ san }) => san).join(" · ")}
    </p>}
    <div className="variations">
      <Variation fen={prompt.fen} orientation={prompt.side}
        title={feedback.replySource === "game" ? "Played in the game" : "Played move and engine reply"}
        moves={feedback.playedLine} san={feedback.playedSAN} />
      <Variation fen={prompt.fen} orientation={prompt.side} title="Stronger continuation" moves={feedback.betterLine} san={feedback.betterSAN} />
    </div>
    <Link className="text-button" href={`/games/${encodeURIComponent(feedback.sourceGameId)}?ply=${feedback.ply}`}>Open source game</Link>
  </section>;
}

export function formatDueDate(date: string) {
  const [year, month, day] = date.split("-").map(Number);
  return new Intl.DateTimeFormat(undefined, { dateStyle: "medium" }).format(new Date(year, month - 1, day));
}

function Variation({ fen, orientation, title, moves, san }: { fen: string; orientation: Color; title: string; moves: string[]; san?: string[] }) {
  const positions = variationPositions(fen, moves);
  const [index, setIndex] = useState(Math.min(1, positions.length - 1));
  return <section aria-label={title} className="variation">
    <h3>{title}</h3>
    {(positions.length > 1) ? <>
      <Board fen={positions[index]} orientation={orientation} lastMove={moves[index - 1]} ply={index} />
      <div className="variation-controls">
        <button type="button" className="secondary" disabled={index === 0} aria-label={`Previous move in ${title}`}
          onClick={() => setIndex(index - 1)}>←</button>
        <span aria-live="polite">{index === 0 ? "Start" : san?.[index - 1] ?? moves[index - 1]}</span>
        <button type="button" className="secondary" disabled={index >= positions.length - 1} aria-label={`Next move in ${title}`}
          onClick={() => setIndex(index + 1)}>→</button>
      </div>
    </> : <p className="muted">No continuation available.</p>}
  </section>;
}
