import assert from "node:assert/strict";
import test from "node:test";
import { boardFromFen, initialFen, variationPositions } from "../src/chess.ts";
import { openings } from "../src/openings.ts";

test("every opening variation has a distinct route, one hint per decision and a playable handoff", () => {
  const routes = new Set();
  const keys = new Set();
  for (const opening of openings) {
    for (const line of opening.lines) {
      const key = opening.id + "/" + line.id;
      const moves = line.moves.map(([uci]) => uci);
      const positions = variationPositions(initialFen, moves);
      assert.ok(!keys.has(key), key);
      keys.add(key);
      const route = opening.color + ":" + moves.join(" ");
      assert.ok(!routes.has(route), key);
      routes.add(route);
      assert.equal(positions.length, moves.length + 1, key);
      assert.ok(line.plan.trim(), key);
      let turns = 0;
      line.moves.forEach(([uci, san], ply) => {
        const side = positions[ply].split(" ")[1];
        const piece = boardFromFen(positions[ply]).get(uci.slice(0, 2));
        assert.equal(piece?.color[0], side, key);
        assert.ok(san.trim(), key);
        if (side === opening.color[0]) assert.ok(line.hints[turns++]?.trim(), key);
      });
      assert.equal(line.hints.length, turns, key);
      assert.notEqual(positions.at(-1).split(" ")[1], opening.color[0], key);
    }
  }
  assert.ok(keys.size >= 32);
});
