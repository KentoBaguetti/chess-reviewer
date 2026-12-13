import { initialFen } from "./chess";
import { ApiError } from "./errors";
import type { Color, Game, Job, ReviewSummary, Status } from "./models";

const demoGame: Game = {
  id: "replay-demo",
  white: "River",
  black: "Alder",
  result: "0-1",
  playerColor: "white",
  playedAt: null,
  timeClass: null,
  rated: null,
  rating: null,
  source: "pgn",
  reviewStatus: "complete",
  initialFen,
  pgn: '[White "River"]\n[Black "Alder"]\n[Result "0-1"]\n\n1. f3 e5 2. g4 Qh4# 0-1',
  moves: [
    { ply: 1, uci: "f2f3", san: "f3", fen: "rnbqkbnr/pppppppp/8/8/8/5P2/PPPPP1PP/RNBQKBNR b KQkq - 0 1" },
    { ply: 2, uci: "e7e5", san: "e5", fen: "rnbqkbnr/pppp1ppp/8/4p3/8/5P2/PPPPP1PP/RNBQKBNR w KQkq e6 0 2" },
    { ply: 3, uci: "g2g4", san: "g4", fen: "rnbqkbnr/pppp1ppp/8/4p3/6P1/5P2/PPPPP2P/RNBQKBNR b KQkq g3 0 2" },
    { ply: 4, uci: "d8h4", san: "Qh4#", fen: "rnb1kbnr/pppp1ppp/8/4p3/6Pq/5P2/PPPPP2P/RNBQKBNR w KQkq - 1 3" },
  ],
};

const status: Status = { version: "fixtures", engineAvailable: false, timezone: "UTC", username: null };
const analysisJob: Job = {
  id: "demo-analysis", kind: "analysis", state: "completed", gameId: demoGame.id,
  completed: 5, total: 5, phase: "completed", error: null, counts: null,
};

function demoReview(game: Game): ReviewSummary {
  const black = game.playerColor === "black";
  return {
    gameId: game.id, legacy: false, accuracy: { within: black ? 2 : 0, total: 2 },
    strengths: black ? [{
      ply: 3, fen: game.moves[2].fen, side: "black", label: "Great",
      explanation: "You spotted the open diagonal to the king and gave checkmate. Developing the knight gives White time to make room for the king on e2.",
      playedLine: ["d8h4"], playedSAN: ["Qh4#"],
      alternativeLine: ["b8c6", "e2e3", "d8h4", "e1e2"], alternativeSAN: ["Nc6", "e3", "Qh4+", "Ke2"],
    }] : [],
    improvements: black ? [] : [{
      ply: 2, fen: game.moves[1].fen, side: "white", label: "Blunder",
      explanation: "Pushing the g-pawn two squares left your king open to mate on h4. Moving it just one square blocks the diagonal.",
      playedLine: ["g2g4", "d8h4"], playedSAN: ["g4", "Qh4#"],
      alternativeLine: ["g2g3", "d7d5"], alternativeSAN: ["g3", "d5"],
    }],
  };
}

export function fixtureRequest<T>(path: string, options: { method?: string; data?: unknown }): T {
  const color = localStorage.getItem("chesslab.fixture.color") as Color | null;
  const game = { ...demoGame, playerColor: color ?? demoGame.playerColor };
  const { pgn: _pgn, initialFen: _fen, moves: _moves, ...summary } = game;
  const pathname = path.split("?")[0];
  let result: unknown;

  if (pathname === "/openings/games") {
    result = { items: [] };
  } else if (pathname === "/openings/progress") {
    const choices = JSON.parse(localStorage.getItem("chesslab.fixture.choices") ?? "{}");
    const update = options.data as { key: string; choice?: string } | undefined;
    if (update?.choice) {
      choices[update.key] = update.choice;
      localStorage.setItem("chesslab.fixture.choices", JSON.stringify(choices));
    }
    result = { today: new Date().toISOString().slice(0, 10), cards: {}, choices };
  } else if (pathname === "/status") {
    result = status;
  } else if (pathname === "/games") {
    result = { items: [summary], total: 1, limit: 20, offset: 0 };
  } else if (pathname === "/imports/pgn") {
    if (!(options.data as { pgn: string }).pgn.includes("1. f3 e5 2. g4 Qh4#")) {
      throw new ApiError({ code: "fixture_only", message: "Fixture mode accepts the sample game’s PGN.", retryable: false }, 400);
    }
    result = { gameId: game.id, existing: true };
  } else if (pathname === "/jobs") {
    result = { items: [analysisJob] };
  } else if (pathname === `/jobs/${analysisJob.id}`) {
    result = analysisJob;
  } else if (pathname === `/games/${game.id}/analysis`) {
    result = { gameId: game.id, perspective: "white", points: [
      { ply: 3, centipawns: null, mate: -1, expectedScore: 0 },
      { ply: 4, centipawns: null, mate: 0, expectedScore: 0 },
    ] };
  } else if (pathname === `/games/${game.id}/review`) {
    result = { gameId: game.id, complete: true, moments: [] };
  } else if (pathname === `/games/${game.id}/review/summary`) {
    result = demoReview(game);
  } else if (pathname === `/games/${game.id}`) {
    if (options.method === "PATCH") {
      game.playerColor = (options.data as { playerColor: Color }).playerColor;
      localStorage.setItem("chesslab.fixture.color", game.playerColor);
    }
    result = game;
  } else if (pathname === "/exercises" || pathname === "/practice/due") {
    result = { items: [] };
  } else if (pathname === "/practice/set") {
    result = { focus: null, focusGames: 0, items: [] };
  } else {
    throw new ApiError({ code: "not_found", message: "This item is unavailable in fixture mode.", retryable: false }, 404);
  }
  return result as T;
}
