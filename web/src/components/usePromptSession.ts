import { useEffect, useRef, useState } from "react";
import { api } from "../api";
import { ApiError } from "../errors";
import { matchesFeedbackScope } from "../feedback";
import type { Attempt, Drill, Feedback, Prompt } from "../models";

export interface SessionOptions {
  prompt: Prompt;
  mode: Attempt["mode"];
  dueOccurrenceId?: string;
  previousAttemptId?: string;
  onStale?: () => void;
  onFeedback?: (feedback: Feedback, mode: Attempt["mode"]) => void;
}

interface GradeSnapshot {
  feedback: Feedback;
  mode: Attempt["mode"];
  playedMove?: string;
  drill?: Drill;
}

function useSavedAnswer({ prompt, previousAttemptId, dueOccurrenceId }: SessionOptions) {
  const [feedback, setFeedback] = useState<Feedback>();
  const [loadingPast, setLoadingPast] = useState(Boolean(previousAttemptId));
  const [priorError, setPriorError] = useState<unknown>();
  const [reload, setReload] = useState(0);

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

  function reloadAnswer() {
    setLoadingPast(true);
    setReload((value) => value + 1);
  }

  return { feedback, setFeedback, loadingPast, priorError, reloadAnswer };
}

// Keep the original request (including its ID and drill version) for a network retry.
type Submission =
  | { kind: "attempt"; input: Attempt }
  | { kind: "drill"; run: () => Promise<Drill>; move?: string; fromFinished?: boolean };

export function usePromptSession(options: SessionOptions) {
  const { prompt, mode, dueOccurrenceId, onFeedback, onStale } = options;
  const { feedback, setFeedback, loadingPast, priorError, reloadAnswer } = useSavedAnswer(options);
  const [attemptMode, setAttemptMode] = useState(mode);
  const [pending, setPending] = useState(false);
  const [submittingError, setSubmittingError] = useState<unknown>();
  const [failed, setFailed] = useState<Submission>();
  const [playedMove, setPlayedMove] = useState<string>();
  const [drill, setDrill] = useState<Drill>();
  const [scheduledAssisted, setScheduledAssisted] = useState(false);
  const [returnToGrade, setReturnToGrade] = useState<GradeSnapshot>();
  const busy = useRef(false);
  const active = useRef(true);

  useEffect(() => {
    active.current = true;
    return () => { active.current = false; };
  }, []);

  const occurrence = attemptMode === "scheduled" ? dueOccurrenceId : undefined;

  async function submit(request: Submission) {
    const fromFinished = request.kind === "drill" && request.fromFinished;
    if (busy.current || (feedback && !fromFinished) || (request.kind === "attempt" && loadingPast)) return;
    const resultMode = request.kind === "attempt" ? request.input.mode : fromFinished ? "retry" : attemptMode;
    const expectedOccurrence = request.kind === "attempt" ? request.input.dueOccurrenceId : fromFinished ? undefined : occurrence;
    busy.current = true;
    setPending(true);
    setSubmittingError(undefined);
    setFailed(undefined);
    setPlayedMove(request.kind === "attempt" ? request.input.move : request.move);
    try {
      let result: Drill | undefined;
      let answer: Feedback | undefined;
      if (request.kind === "attempt") {
        answer = await api.attempt(prompt.id, request.input);
      } else {
        result = await request.run();
        answer = result.feedback;
      }
      if (!active.current) return;
      if (answer && !matchesFeedbackScope(answer, expectedOccurrence)) {
        throw new ApiError({ code: "scope_mismatch", message: "The answer belongs to a different attempt.", retryable: false }, 409);
      }
      if (result) {
        if (fromFinished && feedback) {
          setReturnToGrade((original) => original ?? { feedback, mode: attemptMode, playedMove, drill });
        }
        setPlayedMove(undefined);
        setDrill(result);
        setAttemptMode(resultMode);
        if (resultMode === "scheduled" && result.undoCount) setScheduledAssisted(true);
      }
      setFeedback(answer);
      if (answer) onFeedback?.(answer, resultMode);
    } catch (problem) {
      if (!active.current) return;
      setPlayedMove(undefined);
      setSubmittingError(problem);
      if (!(problem instanceof ApiError) || problem.retryable) setFailed(request);
    } finally {
      busy.current = false;
      if (active.current) setPending(false);
    }
  }

  function startDrill() {
    const input = { requestId: crypto.randomUUID(), mode: attemptMode, dueOccurrenceId: occurrence };
    void submit({ kind: "drill", run: () => api.startDrill(prompt.id, input) });
  }

  function play(action: Attempt["action"], move?: string) {
    if (failed) return;
    const input = { requestId: crypto.randomUUID(), action, move, dueOccurrenceId: occurrence };
    if (!drill) {
      void submit({ kind: "attempt", input: { ...input, mode: attemptMode } });
      return;
    }
    const step = { ...input, version: drill.version };
    void submit({ kind: "drill", run: () => api.drillStep(prompt.id, drill.id, step), move });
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
    void submit({ kind: "drill", run: () => api.drillStep(prompt.id, id, input), fromFinished: Boolean(feedback) });
  }

  const blockedRetryId = feedback && submittingError instanceof ApiError && submittingError.code === "retry_in_progress"
    ? submittingError.retryId : undefined;

  function resumeBlockingRetry() {
    if (!feedback || !blockedRetryId) return;
    const input = { requestId: crypto.randomUUID(), mode: "retry" as const, resumeRetryId: blockedRetryId };
    void submit({ kind: "drill", run: () => api.startDrill(prompt.id, input), fromFinished: true });
  }

  const stale = attemptMode === "scheduled" && !feedback && Boolean(onStale) &&
    submittingError instanceof ApiError && submittingError.status === 409;

  function backToSingleMove() {
    setDrill(undefined);
    setFailed(undefined);
    setSubmittingError(undefined);
  }

  function retryPosition() {
    if (!feedback) return;
    if (attemptMode === "scheduled" && feedback.nextDueDate) {
      setReturnToGrade({ feedback, mode: attemptMode, playedMove, drill });
    }
    setAttemptMode(feedback.verdict === "ungraded" ? mode : "retry");
    setFeedback(undefined);
    setPlayedMove(undefined);
    backToSingleMove();
  }

  function restoreGrade() {
    if (!returnToGrade) return;
    setAttemptMode(returnToGrade.mode);
    setFeedback(returnToGrade.feedback);
    setDrill(returnToGrade.drill);
    setPlayedMove(returnToGrade.playedMove);
    setFailed(undefined);
    setSubmittingError(undefined);
    setReturnToGrade(undefined);
  }

  return {
    attemptMode, feedback, drill, playedMove, scheduledAssisted, pending, stale,
    loadingPast, priorError, reloadAnswer, submittingError, blockedRetryId,
    locked: pending || stale || Boolean(failed),
    canUndo: Boolean(undoSource?.id && undoSource.version !== undefined && undoSource.line.length),
    canRestoreGrade: returnToGrade && feedback?.attemptId !== returnToGrade.feedback.attemptId,
    retrySubmission: stale ? onStale : failed ? () => void submit(failed) : undefined,
    startDrill, play, undo, resumeBlockingRetry, backToSingleMove, retryPosition, restoreGrade,
  };
}
