import assert from "node:assert/strict";
import test from "node:test";
import { boardFromFen, boardSquares, formatTimeControl, initialFen, isDark, isPromotion, moveGroups, pieceShifts, variationPositions } from "../src/chess.ts";

test("rotation keeps coordinates and board colors anchored to the actual squares", () => {
  assert.equal(boardSquares("white")[0], "a8");
  assert.equal(boardSquares("black")[0], "h1");
  assert.equal(boardSquares("black").at(-1), "a8");
  assert.equal(isDark("a1"), true);
  assert.equal(isDark("a8"), false);
  assert.deepEqual(boardFromFen(initialFen).get("e8"), { color: "black", type: "k" });
  assert.deepEqual(boardFromFen(initialFen).get("e1"), { color: "white", type: "k" });
});

test("move numbers honor a PGN with Black to move from a setup position", () => {
  assert.deepEqual(moveGroups(["...Kd7", "Kf3", "...Kc6"], "8/4k3/8/8/8/8/4K3/8 b - - 0 41"), [
    { number: 41, black: "...Kd7" },
    { number: 42, white: "Kf3", black: "...Kc6" },
  ]);
});

test("verified lines replay en passant, castling and underpromotion", () => {
  const [_, enPassant] = variationPositions("4k3/8/8/3pP3/8/8/8/4K3 w - d6 0 2", ["e5d6"]);
  assert.equal(boardFromFen(enPassant).get("d5"), undefined);
  assert.deepEqual(boardFromFen(enPassant).get("d6"), { color: "white", type: "p" });
  const [__, castled] = variationPositions("4k3/8/8/8/8/8/8/R3K2R w KQ - 0 1", ["e1c1"]);
  assert.deepEqual(boardFromFen(castled).get("d1"), { color: "white", type: "r" });
  assert.deepEqual(boardFromFen(castled).get("c1"), { color: "white", type: "k" });
  const start = "7k/P7/8/8/8/8/8/4K3 w - - 0 1";
  assert.equal(isPromotion(boardFromFen(start).get("a7"), "a8"), true);
  assert.deepEqual(boardFromFen(variationPositions(start, ["a7a8n"])[1]).get("a8"), { color: "white", type: "n" });
});

test("time controls display seconds as a readable duration without inventing missing metadata", () => {
  assert.equal(formatTimeControl("600+5"), "10 min + 5 sec");
  assert.equal(formatTimeControl("90"), "1 min 30 sec");
  assert.equal(formatTimeControl("40/7200:3600"), "40/7200:3600");
  assert.equal(formatTimeControl("-"), undefined);
  assert.equal(formatTimeControl(null), undefined);
});

test("move animation follows destinations and reverses both pieces when undoing castling", () => {
  const position = boardFromFen("4k3/8/8/8/8/8/8/R3K2R w KQ - 0 1");
  assert.deepEqual(pieceShifts("e1g1", position, false), [{ from: "e1", to: "g1" }, { from: "h1", to: "f1" }]);
  assert.deepEqual(pieceShifts("e1c1", position, true), [{ from: "c1", to: "e1" }, { from: "d1", to: "a1" }]);
  assert.deepEqual(pieceShifts("e2e4", boardFromFen(initialFen), true), [{ from: "e4", to: "e2" }]);
});

test("opening positions keep legal-move state for castling and en passant", () => {
  const positions = variationPositions(initialFen, ["e2e4", "a7a6", "e4e5", "d7d5", "e5d6"]);
  assert.equal(positions[4].split(" ").slice(1).join(" "), "w KQkq d6 0 3");
  assert.equal(positions[5].split(" ").slice(1).join(" "), "b KQkq - 0 3");
  const castle = variationPositions("r3k2r/8/8/8/8/8/8/R3K2R w KQkq - 0 8", ["e1g1", "a8a1"]);
  assert.equal(castle[1], "r3k2r/8/8/8/8/8/8/R4RK1 b kq - 1 8");
  assert.equal(castle[2].split(" ").slice(1).join(" "), "w k - 0 9");
});
