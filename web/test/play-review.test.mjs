import assert from "node:assert/strict";
import test from "node:test";
import { initialFen } from "../src/chess.ts";
import { continuationPGN } from "../src/playReview.ts";

const afterE4 = "rnbqkbnr/pppppppp/8/8/4P3/8/PPPP1PPP/RNBQKBNR b KQkq e3 0 1";
const source = { id: "source", initialFen, moves: [{ san: "e4", fen: afterE4 }] };
const game = {
  id: "abc123", gameId: source.id, startPly: 1, playerColor: "black",
  playerRating: 1400, engineRating: 1500, result: "1-0",
  line: [{ san: "e5" }, { san: "Nf3" }, { san: "Nc6" }],
};

test("the continuation begins after the selected ply, excluding earlier moves", () => {
  const pgn = continuationPGN(game, source);
  assert.ok(pgn.includes('[White "Stockfish (abc123)"]\n[Black "You"]'));
  assert.ok(pgn.includes('[WhiteElo "1500"]\n[BlackElo "1400"]'));
  assert.ok(pgn.endsWith(`[Result "1-0"]\n[SetUp "1"]\n[FEN "${afterE4}"]\n\n1... e5 2. Nf3 Nc6 1-0`));
});

test("opening continuations honor the setup move number and distinguish repeated sessions", () => {
  const opening = { ...game, openingFen: afterE4.replace(/1$/, "34"), result: "1/2-1/2" };
  const pgn = continuationPGN(opening);
  assert.ok(pgn.endsWith("34... e5 35. Nf3 Nc6 1/2-1/2"));
  assert.equal(continuationPGN(opening), pgn);
  assert.match(continuationPGN({ ...opening, id: "abc124" }), /White "Stockfish \(abc124\)"/);
});

test("a replay from ply zero uses the source initial FEN and preserves White's rating", () => {
  const pgn = continuationPGN({ ...game, playerColor: "white", startPly: 0, line: [{ san: "e4" }] }, source);
  assert.ok(pgn.includes('[White "You"]\n[Black "Stockfish (abc123)"]\n[WhiteElo "1400"]\n[BlackElo "1500"]'));
  assert.ok(pgn.endsWith(`[FEN "${initialFen}"]\n\n1. e4 1-0`));
});

test("refuse unfinished, empty or unresolvable continuations", () => {
  assert.throws(() => continuationPGN({ ...game, result: "*" }, source), /Finish/);
  assert.throws(() => continuationPGN({ ...game, line: [] }, source), /Finish/);
  assert.throws(() => continuationPGN(game, { ...source, id: "wrong" }), /starting position/);
  assert.throws(() => continuationPGN({ ...game, startPly: 2 }, source), /starting position/);
});
