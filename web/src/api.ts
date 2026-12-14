import type {
  OpeningProgress, OpeningUpdate, OpeningGame, Analysis, Attempt, Color, Drill, DrillStart, DrillStep, DueOccurrence, ErrorBody, Exercise, Feedback, Game,
  GamePage, Job, Moment, PlayGame, PlaySource, PlayTurn, PracticeSet, Prompt, RapidProgress, RestorePreview, Review, ReviewSummary, SavedExercise, Status,
} from "./models";
import { fixtureRequest } from "./fixtures";

import { ApiError } from "./errors";

interface RequestOptions {
  signal?: AbortSignal;
  method?: "GET" | "POST" | "PATCH";
  data?: unknown;
  raw?: string;
  headers?: Record<string, string>;
}

async function request<T>(path: string, options: RequestOptions = {}): Promise<T> {
  if (import.meta.env.MODE === "fixtures" || (import.meta.env.DEV && import.meta.env.VITE_CHESSLAB_FIXTURES === "1")) {
    return fixtureRequest<T>(path, options);
  }

  let response: Response;
  try {
    response = await fetch(`/api/v1${path}`, {
      method: options.method ?? "GET",
      headers: options.data === undefined && options.raw === undefined ? options.headers : { "Content-Type": "application/json", ...options.headers },
      body: options.raw ?? (options.data === undefined ? undefined : JSON.stringify(options.data)),
      signal: options.signal,
    });
  } catch (error) {
    if (options.signal?.aborted) throw error;
    throw new ApiError({
      code: "disconnected", message: "Start Chess Lab’s local service, then try again.", retryable: true,
    }, 0);
  }
  const contentType = response.headers.get("Content-Type") ?? "";
  if (response.ok && contentType.includes("application/json")) return response.json();
  if (!response.ok && contentType.includes("application/json")) {
    throw new ApiError(await response.json() as ErrorBody, response.status);
  }
  throw new ApiError({
    code: "service_unavailable", message: "Chess Lab’s local service did not respond. Check that it is running.",
    retryable: true,
  }, response.status);
}

const id = encodeURIComponent;
export const api = {
  openingProgress: (signal?: AbortSignal) => request<OpeningProgress>("/openings/progress", { signal }),
  recordOpening: (data: OpeningUpdate) => request<OpeningProgress>("/openings/progress", { method: "POST", data }),
  openingGames: (signal?: AbortSignal) => request<{ items: OpeningGame[] }>("/openings/games", { signal }),
  explore: (fen: string, move: string, signal: AbortSignal) =>
    request<{ fen: string; san: string; score: number; best: string; bestSAN: string; bestScore: number;
      reply?: string; replySAN?: string; outcome?: string }>("/review/explore", { method: "POST", data: { fen, move }, signal }),
  evaluateOpening: (fen: string, move: string, signal?: AbortSignal) =>
    request<{ fen: string; san: string; loss: number }>("/openings/evaluate", { method: "POST", data: { fen, move }, signal }),
  legalMoves: (fen: string, signal: AbortSignal) => request<string[]>(`/legal-moves?fen=${id(fen)}`, { signal }),
  status: (signal?: AbortSignal) => request<Status>("/status", { signal }),
  games: (offset = 0, signal?: AbortSignal, filters = "") => request<GamePage>(`/games?limit=20&offset=${offset}${filters ? "&" + filters : ""}`, { signal }),
  game: (gameId: string, signal?: AbortSignal) => request<Game>(`/games/${id(gameId)}`, { signal }),
  importPGN: (pgn: string, playerColor?: Color) =>
    request<{ gameId: string; existing: boolean }>("/imports/pgn", { method: "POST", data: { pgn, playerColor } }),
  setPlayerColor: (gameId: string, playerColor: Color) =>
    request<Game>(`/games/${id(gameId)}`, { method: "PATCH", data: { playerColor } }),
  importChesscom: (username: string, older = false) =>
    request<{ jobId: string }>("/imports/chesscom", { method: "POST", data: { username, older } }),
  startAnalysis: (gameId: string) =>
    request<{ jobId: string }>(`/games/${id(gameId)}/analysis`, { method: "POST", data: {} }),
  jobs: (signal?: AbortSignal) => request<{ items: Job[] }>("/jobs", { signal }),
  job: (jobId: string, signal?: AbortSignal) => request<Job>(`/jobs/${id(jobId)}`, { signal }),
  cancel: (jobId: string) => request<Job>(`/jobs/${id(jobId)}/cancel`, { method: "POST", data: {} }),
  analysis: (gameId: string, signal?: AbortSignal) =>
    request<Analysis>(`/games/${id(gameId)}/analysis`, { signal }),
  review: (gameId: string, signal?: AbortSignal) => request<Review>(`/games/${id(gameId)}/review`, { signal }),
  reviewSummary: (gameId: string, signal: AbortSignal, reveal: boolean) =>
    request<ReviewSummary>(`/games/${id(gameId)}/review/summary${reveal ? "?reveal=true" : ""}`, { signal }),
  prompt: (promptId: string, signal?: AbortSignal) => request<Prompt>(`/prompts/${id(promptId)}`, { signal }),
  attempt: (promptId: string, data: Attempt) =>
    request<Feedback>(`/prompts/${id(promptId)}/attempts`, { method: "POST", data }),
  startDrill: (promptId: string, data: DrillStart) =>
    request<Drill>(`/prompts/${id(promptId)}/drills`, { method: "POST", data }),
  drillStep: (promptId: string, drillId: string, data: DrillStep) =>
    request<Drill>(`/prompts/${id(promptId)}/drills/${id(drillId)}/steps`, { method: "POST", data }),
  startPlay: (source: PlaySource, input: { requestId: string; rating?: number }, signal?: AbortSignal) =>
    request<PlayGame>("/play", { method: "POST", data: { ...source, ...input }, signal }),
  playGame: (gameId: string, signal?: AbortSignal) => request<PlayGame>(`/play/${id(gameId)}`, { signal }),
  playTurn: (gameId: string, data: PlayTurn) =>
    request<PlayGame>(`/play/${id(gameId)}/turns`, { method: "POST", data }),
  feedback: (promptId: string, attemptId: string, dueOccurrenceId?: string, signal?: AbortSignal) =>
    request<Feedback>(`/prompts/${id(promptId)}/attempts/${id(attemptId)}/feedback${dueOccurrenceId ? `?dueOccurrenceId=${id(dueOccurrenceId)}` : ""}`, { signal }),
  labelMoment: (momentId: string, data: { theme?: string; useful?: boolean; skipReason?: string }) =>
    request<Moment>(`/moments/${id(momentId)}`, { method: "PATCH", data }),
  finishReview: (gameId: string) =>
    request<Review>(`/games/${id(gameId)}/review/complete`, { method: "POST", data: {} }),
  saveExercise: (momentId: string) => request<Exercise>("/exercises", { method: "POST", data: { momentId } }),
  exercises: (signal?: AbortSignal) => request<{ items: SavedExercise[] }>("/exercises", { signal }),
  progress: (signal: AbortSignal, baselineEnd?: string) =>
    request<RapidProgress>("/progress/rapid" + (baselineEnd ? "?baselineEnd=" + id(baselineEnd) : ""), { signal }),
  saveSettings: (data: { timezone: string; username: string | null }) =>
    request<Status>("/settings", { method: "PATCH", data }),
  previewRestore: (raw: string) =>
    request<RestorePreview>("/restore/preview", { method: "POST", raw }),
  restore: (raw: string, token: string) =>
    request<{ counts: Record<string, number> }>("/restore", { method: "POST", raw, headers: { "X-Restore-Token": token } }),
  due: (signal?: AbortSignal) => request<{ items: DueOccurrence[] }>("/practice/due", { signal }),
  practiceSet: (signal?: AbortSignal) => request<PracticeSet>("/practice/set", { signal }),
};
