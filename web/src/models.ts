export type Color = "white" | "black";

export interface Status {
  version: string;
  engineAvailable: boolean;
  timezone: string;
  username: string | null;
}

export interface GameSummary {
  id: string;
  white: string;
  black: string;
  result: string;
  playerColor: Color | null;
  playedAt: string | null;
  timeClass: string | null;
  timeControl?: string | null;
  rated: boolean | null;
  rating: number | null;
  source: "pgn" | "chesscom";
  reviewStatus: "unreviewed" | "in_progress" | "complete";
}

export interface Move {
  ply: number;
  uci: string;
  san: string;
  fen: string;
}

export interface Game extends GameSummary {
  initialFen: string;
  moves: Move[];
  pgn: string;
}

export interface GamePage {
  items: GameSummary[];
  total: number;
  limit: number;
  offset: number;
}

export interface ErrorBody {
  code: string;
  message: string;
  retryable: boolean;
}

export type JobState = "queued" | "running" | "completed" | "failed" | "cancelled";
export interface ImportCounts { imported: number; existing: number; skipped: number; failed: number }
export interface Job {
  id: string;
  kind: "chesscom" | "analysis";
  state: JobState;
  gameId: string | null;
  completed: number;
  total: number | null;
  phase: string;
  error: ErrorBody | null;
  counts: ImportCounts | null;
}

export interface ScorePoint {
  ply: number;
  centipawns: number | null;
  mate: number | null;
  expectedScore: number | null;
}

export interface Analysis {
  gameId: string;
  perspective: "white";
  points: ScorePoint[];
}

export interface Moment {
  id: string;
  promptId: string;
  ply: number;
  addressed: boolean;
  attemptId: string | null;
  theme: string | null;
  useful: boolean | null;
  skipReason: string | null;
  exerciseId: string | null;
}

export interface Review {
  gameId: string;
  complete: boolean;
  moments: Moment[];
}

export interface Prompt {
  id: string;
  fen: string;
  side: Color;
  actions: ("move" | "reveal" | "play_out")[];
}

export interface Attempt {
  requestId: string;
  mode: "review" | "scheduled" | "retry";
  action: "move" | "reveal";
  move?: string;
  dueOccurrenceId?: string;
}

export interface Feedback {
  attemptId: string;
  dueOccurrenceId: string | null;
  verdict: "correct" | "incorrect" | "revealed" | "ungraded";
  playedLine: string[];
  playedSAN?: string[];
  replySource: "game" | "engine";
  betterLine: string[];
  betterSAN?: string[];
  explanation: string;
  nextDueDate: string | null;
  sourceGameId: string;
  ply: number;
  drill?: DrillSummary;
}

export interface DrillSummary {
  goal: { kind: "mate" | "line"; moves: number };
  line: Move[];
}

export interface Drill extends DrillSummary {
  id: string;
  version: number;
  fen: string;
  feedback?: Feedback;
}

export type DrillStart = Pick<Attempt, "requestId" | "mode" | "dueOccurrenceId">;
export type DrillStep = Omit<Attempt, "mode"> & { version: number };

export interface Exercise {
  id: string;
  momentId: string;
  dueDate: string;
}

export interface SavedExercise extends Exercise {
  gameId: string;
  white: string;
  black: string;
  ply: number;
}

export interface DueOccurrence {
  occurrenceId: string;
  exerciseId: string;
  promptId: string;
  dueDate: string;
}

export interface RatingPoint { gameId: string; playedAt: string; rating: number }
export interface ThemeCount { theme: string; gameCount: number; gameIds: string[] }

export interface RapidWindow {
  gameCount: number;
  reviewedCount: number;
  missingRatingCount: number;
  themes: ThemeCount[];
}

export interface RapidProgress {
  excludedMetadataCount?: number;
  ratings: RatingPoint[];
  recent: RapidWindow;
  previous: RapidWindow;
  firstTry: { correct: number; total: number };
}

export interface RestorePreview {
  token: string;
  counts: Record<string, number>;
}
