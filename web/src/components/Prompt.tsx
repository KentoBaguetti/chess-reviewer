import { useEffect, useRef, useState } from "react";
import type { ReactNode } from "react";
import { api } from "../api";
import { variationPositions } from "../chess";
import { ApiError } from "../errors";
import { matchesFeedbackScope } from "../feedback";
import type { Attempt, Color, Drill, Feedback, Prompt } from "../models";
import { Link } from "../navigation";
import { Board } from "./Board";
import { playHref } from "./Play";
import { ErrorNotice, Loading } from "./States";

const verdicts: Record<Feedback["verdict"], string> = {
  correct: "Correct",
  incorrect: "Try another approach",
  revealed: "Answer revealed",
  ungraded: "This move could not be graded",
};

interface PromptSessionProps {
  prompt: Prompt;
  mode: Attempt["mode"];
  dueOccurrenceId?: string;
  previousAttemptId?: string;
  focusBoard?: boolean;
  onStale?: () => void;
  onFeedback?: (feedback: Feedback, mode: Attempt["mode"]) => void;
  children?: (feedback?: Feedback) => ReactNode;
}

interface GradeSnapshot {
  feedback: Feedback;
  mode: Attempt["mode"];
  playedMove?: string;
  drill?: Drill;
}

export function PromptSession({ prompt, focusBoard, mode, previousAttemptId, dueOccurrenceId, onFeedback, onStale, children }: PromptSessionProps) {
  const [attemptMode, setAttemptMode] = useState<Attempt["mode"]>(mode);
  const [feedback, setFeedback] = useState<Feedback>();
  const [pending, setPending] = useState(false);
  const [loadingPast, setLoadingPast] = useState(Boolean(previousAttemptId));
  const [priorError, setPriorError] = useState<unknown>();
  const [reload, setReload] = useState(0);
  const [submittingError, setSubmittingError] = useState<unknown>();
  const [failedAttempt, setFailedAttempt] = useState<Attempt>();
  const [playedMove, setPlayedMove] = useState<string>();
  const [drill, setDrill] = useState<Drill>();
  const [drillRetry, setDrillRetry] = useState<() => void>();
  const [scheduledAssisted, setScheduledAssisted] = useState(false);
  const [returnToGrade, setReturnToGrade] = useState<GradeSnapshot>();
  const busy = useRef(false);
  const active = useRef(true);

  useEffect(() => {
    active.current = true;
    return () => { active.current = false; };
  }, []);

  useEffect(() => {
    if (!previousAttemptId) return;
    const controller = new AbortController();
    api.feedback(prompt.id, previousAttemptId, dueOccurrenceId, controller.signal).then((result) => {
      if (controller.signal.aborted) return;
      setLoadingPast(false);
      if (!matchesFeedbackScope(result, dueOccurrenceId, previousAttemptId)) {
        setPriorError(new Error("The saved answer belongs to a different attempt."));
        return;
      }
      setFeedback(result);
      setPriorError(undefined);
    }, (error: unknown) => {
      if (controller.signal.aborted) return;
      setPriorError(error);
      setLoadingPast(false);
    });
    return () => controller.abort();
  }, [prompt.id, previousAttemptId, dueOccurrenceId, reload]);

  async function submit(attempt: Attempt) {
    if (busy.current || feedback || loadingPast) return;
    busy.current = true;
    setPending(true);
    setSubmittingError(undefined);
    setFailedAttempt(undefined);
    setPlayedMove(attempt.move);
    try {
      const response = await api.attempt(prompt.id, attempt);
      if (!active.current) return;
      if (!matchesFeedbackScope(response, attempt.dueOccurrenceId)) {
        throw new ApiError({ code: "scope_mismatch", message: "The answer belongs to a different attempt.", retryable: false }, 409);
      }
      setFeedback(response);
      onFeedback?.(response, attempt.mode);
    } catch (problem) {
      if (!active.current) return;
      setPlayedMove(undefined);
      setSubmittingError(problem);
      if (!(problem instanceof ApiError) || problem.retryable) setFailedAttempt(attempt);
    } finally {
      busy.current = false;
      if (active.current) setPending(false);
    }
  }

  function startAttempt(action: Attempt["action"], move?: string) {
    if (failedAttempt) return;
    void submit({
      requestId: crypto.randomUUID(),
      mode: attemptMode,
      action,
      move,
      dueOccurrenceId: attemptMode === "scheduled" ? dueOccurrenceId : undefined,
    });
  }

  const occurrence = attemptMode === "scheduled" ? dueOccurrenceId : undefined;

  async function submitDrill(operation: () => Promise<Drill>, move?: string, fromFinished = false) {
    if (busy.current || (feedback && !fromFinished)) return;
    const resultMode = fromFinished ? "retry" : attemptMode;
    busy.current = true;
    setPending(true);
    setSubmittingError(undefined);
    setDrillRetry(undefined);
    setPlayedMove(move);
    try {
      const result = await operation();
      if (!active.current) return;
      if (result.feedback && !matchesFeedbackScope(result.feedback, resultMode === "scheduled" ? occurrence : undefined)) {
        throw new ApiError({ code: "scope_mismatch", message: "The answer belongs to a different attempt.", retryable: false }, 409);
      }
      if (fromFinished && feedback) {
        setReturnToGrade((original) => original ?? { feedback, mode: attemptMode, playedMove, drill });
      }
      setPlayedMove(undefined);
      setDrill(result);
      setAttemptMode(resultMode);
      setFeedback(result.feedback);
      if (resultMode === "scheduled" && result.undoCount) setScheduledAssisted(true);
      if (result.feedback) {
        onFeedback?.(result.feedback, resultMode);
      }
    } catch (problem) {
      if (!active.current) return;
      setPlayedMove(undefined);
      setSubmittingError(problem);
      if (!(problem instanceof ApiError) || problem.retryable) {
        setDrillRetry(() => () => { void submitDrill(operation, move, fromFinished); });
      }
    } finally {
      busy.current = false;
      if (active.current) setPending(false);
    }
  }

  function startDrill() {
    const input = { requestId: crypto.randomUUID(), mode: attemptMode, dueOccurrenceId: occurrence };
    void submitDrill(() => api.startDrill(prompt.id, input));
  }

  function play(action: Attempt["action"], move?: string) {
    if (!drill) {
      startAttempt(action, move);
      return;
    }
    const input = { requestId: crypto.randomUUID(), version: drill.version, action, move, dueOccurrenceId: occurrence };
    void submitDrill(() => api.drillStep(prompt.id, drill.id, input), move);
  }

  const undoSource = feedback?.drill ?? drill;
  function undo(discardRetryId?: string) {
    if (!undoSource?.id || undoSource.version === undefined) return;
    const input = {
      requestId: crypto.randomUUID(), version: undoSource.version, action: "undo" as const,
      dueOccurrenceId: feedback ? feedback.dueOccurrenceId ?? undefined : occurrence,
      discardRetryId,
    };
    const id = undoSource.id;
    void submitDrill(() => api.drillStep(prompt.id, id, input), undefined, Boolean(feedback));
  }

  const blockedRetryId = feedback && submittingError instanceof ApiError && submittingError.code === "retry_in_progress"
    ? submittingError.retryId : undefined;

  function resumeBlockingRetry() {
    if (!feedback || !blockedRetryId) return;
    const input = { requestId: crypto.randomUUID(), mode: "retry" as const, resumeRetryId: blockedRetryId };
    void submitDrill(() => api.startDrill(prompt.id, input), undefined, true);
  }

  const stale = attemptMode === "scheduled" && !feedback && Boolean(onStale) &&
    submittingError instanceof ApiError && submittingError.status === 409;
  const basePosition = drill?.fen ?? prompt.fen;
  const playedPosition = playedMove && variationPositions(basePosition, [playedMove])[1];
  const positionPly = (drill?.line.length ?? 0) + (playedPosition ? 1 : 0);
  const locked = pending || stale || Boolean(failedAttempt || drillRetry);

  if (loadingPast) return <Loading text="Loading your answer…" />;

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
        onMove={feedback ? undefined : (move) => play("move", move)} busy={locked} />
      {drill && drill.line.length > 0 && <p className="drill-line" aria-label="Moves played">
        {drill.line.map(({ san }) => san).join(" · ")}
      </p>}
      {!feedback && scheduledAssisted && attemptMode === "scheduled" && <p className="due-note">
        An undo counts as help for this scheduled attempt.
      </p>}
      <div className="action-row prompt-controls">
        {!feedback && !drill && prompt.actions.includes("play_out") &&
          <button type="button" className="primary" disabled={locked} onClick={startDrill}>Play it out</button>}
        {!feedback && !drill && !locked &&
          <Link className="secondary" href={playHref({ promptId: prompt.id })}>Play vs. Stockfish</Link>}
        {!feedback && prompt.actions.includes("reveal") &&
          <button type="button" className="secondary" disabled={locked} onClick={() => play("reveal")}>Reveal answer</button>}
        {undoSource?.id && undoSource.version !== undefined && undoSource.line.length > 0 &&
          <button type="button" className="secondary" disabled={locked} onClick={() => undo()}>Undo last turn</button>}
        {!feedback && drill && <button type="button" className="text-button" disabled={pending || stale} onClick={() => {
          setDrill(undefined);
          setDrillRetry(undefined);
          setSubmittingError(undefined);
        }}>Back to single move</button>}
        {feedback && <button type="button" className="secondary" disabled={locked} onClick={() => {
          if (attemptMode === "scheduled" && feedback.nextDueDate) {
            setReturnToGrade({ feedback, mode: attemptMode, playedMove, drill });
          }
          setAttemptMode(feedback.verdict === "ungraded" ? mode : "retry");
          setFeedback(undefined);
          setPlayedMove(undefined);
          setDrill(undefined);
          setSubmittingError(undefined);
        }}>{feedback.verdict === "ungraded" ? "Try a different move" : "Retry position"}</button>}
        {returnToGrade && feedback?.attemptId !== returnToGrade.feedback.attemptId &&
          <button type="button" className="text-button" disabled={pending} onClick={() => {
            setAttemptMode(returnToGrade.mode);
            setFeedback(returnToGrade.feedback);
            setDrill(returnToGrade.drill);
            setPlayedMove(returnToGrade.playedMove);
            setFailedAttempt(undefined);
            setDrillRetry(undefined);
            setSubmittingError(undefined);
            setReturnToGrade(undefined);
          }}>Back to graded attempt</button>}
        {pending && <span className="muted" role="status">{drill ? "Stockfish is checking the continuation…" : playedMove ? "Checking your move…" : "Loading…"}</span>}
      </div>
      {priorError !== undefined && <ErrorNotice error={priorError} retry={() => {
        setLoadingPast(true);
        setReload((value) => value + 1);
      }} />}
      {submittingError !== undefined && <ErrorNotice error={submittingError}
        retry={stale ? onStale : drillRetry ?? (failedAttempt ? () => { void submit(failedAttempt); } : undefined)} retryLabel={stale ? "Refresh practice queue" : undefined} />}
      {blockedRetryId && <div className="action-row prompt-controls">
        <button type="button" className="secondary" disabled={locked} onClick={resumeBlockingRetry}>Resume existing retry</button>
        <button type="button" className="secondary" disabled={locked} onClick={() => undo(blockedRetryId)}>Discard retry and undo</button>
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
