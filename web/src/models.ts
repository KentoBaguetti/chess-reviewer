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
  retryId?: string;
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

export interface Highlight {
  ply: number;
  fen: string;
  side: Color;
  label: "Great" | "Best" | "Excellent" | "Inaccuracy" | "Mistake" | "Blunder";
  explanation: string;
  playedLine: string[];
  playedSAN: string[];
  alternativeLine: string[];
  alternativeSAN: string[];
}

export interface ReviewSummary {
  gameId: string;
  legacy: boolean;
  accuracy: { within: number; total: number };
  strengths: Highlight[];
  improvements: Highlight[];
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
  classification?: { severity: string; miss: boolean; loss: number; themes: string[] };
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
  drill?: DrillSummary & { id?: string; version?: number };
  assisted?: boolean;
}

export interface DrillSummary {
  goal: { kind: "mate" | "line"; moves: number };
  line: Move[];
  undoCount?: number;
}

export interface Drill extends DrillSummary {
  id: string;
  version: number;
  fen: string;
  feedback?: Feedback;
}

export type DrillStart = Pick<Attempt, "requestId" | "mode" | "dueOccurrenceId"> & { resumeRetryId?: string };
export type DrillStep = Omit<Attempt, "mode" | "action"> & {
  version: number;
  action: Attempt["action"] | "undo";
  discardRetryId?: string;
};

export type PlaySource = { gameId: string; ply: number } | { promptId: string } | { fen: string; playerColor: Color };

export interface PlayGame {
  openingFen?: string;
  id: string;
  gameId: string;
  startPly: number;
  fen: string;
  playerColor: Color;
  playerRating: number;
  targetRating: number;
  engineRating: number;
  line: Move[];
  version: number;
  result: "*" | "1-0" | "0-1" | "1/2-1/2";
  endReason?: "checkmate" | "resignation" | "draw" | "repetition";
}

export interface PlayTurn {
  requestId: string;
  version: number;
  action: "move" | "resign" | "undo";
  move?: string;
}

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

export interface PracticeSetItem {
  promptId: string;
  theme: string | null;
}

export interface WeaknessExample { gameId: string; ply: number; severity: string; miss: boolean }

export interface WeaknessProfile {
  unclassified?: WeaknessExample[];
  games: number;
  previous: number;
  unknown: number;
  rows: {
    theme: string; games: number; previous: number; misses: number; blunders: number;
    attempts: number; correct: number;
    examples: WeaknessExample[];
  }[];
}

export interface PracticeSet {
  profile?: WeaknessProfile;
  daily?: { date: string; completed: number; items: PracticeSetItem[] };
  focus: string | null;
  focusGames: number;
  items: PracticeSetItem[];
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
  gameIds: string[];
  gameCount: number;
  reviewedCount: number;
  missingRatingCount: number;
  themes: ThemeCount[];
}

export interface RapidProgress {
  pilot?: { baseline: RapidWindow; followUp: RapidWindow };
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

export type OpeningChoice = "primary" | "secondary" | "off";
export type OpeningGrade = "correct" | "hint" | "miss";
export type OpeningUpdate = { key: string } & ({ grade: OpeningGrade } | { choice: OpeningChoice });
export interface OpeningProgress {
  today: string;
  cards: Record<string, { streak: number; due: string; last: string; misses: number }>;
  choices: Record<string, OpeningChoice>;
}
export interface OpeningGame {
  id: string;
  white: string;
  black: string;
  playerColor: Color;
  result: string;
  playedAt: string | null;
  moves: { uci: string; fen: string; expectedScore: number | null }[];
}
