import assert from "node:assert/strict";
import test from "node:test";
import { barLabel, scoreLabel, whiteShare } from "../src/evaluation.ts";

const missing = { ply: 0, centipawns: null, mate: null, expectedScore: null };

test("the bar and chart preserve White’s perspective and distinguish an equal score from missing data", () => {
  const white = { ...missing, centipawns: 125 };
  const black = { ...missing, centipawns: -125 };
  const equal = { ...missing, centipawns: 0 };
  assert.equal(barLabel(white), "+1.25");
  assert.equal(barLabel(black), "-1.25");
  assert.equal(barLabel(equal), "0.00");
  assert.ok(whiteShare(white) > .5 && whiteShare(black) < .5);
  assert.equal(whiteShare(white) + whiteShare(black), 1);
  assert.equal(whiteShare(equal), .5);
  assert.equal(whiteShare(missing), null);
  assert.equal(barLabel(missing), "—");
  assert.equal(scoreLabel(missing), "Score unavailable");
  assert.equal(barLabel({ ...missing, expectedScore: .74 }), "74%");
  assert.equal(whiteShare({ ...missing, expectedScore: .74 }), .74);
});

test("mate zero uses the winner from the score, including a Black win", () => {
  const mate = { ...missing, mate: 0 };
  assert.equal(whiteShare(mate), null);
  assert.equal(barLabel(mate), "#");
  for (const [side, share, distance, notation] of [["Black", 0, -2, "-M2"], ["White", 1, 2, "+M2"]]) {
    const threat = { ...missing, mate: distance };
    const terminal = { ...mate, expectedScore: share };
    assert.equal(scoreLabel(threat), side + " mate in 2");
    assert.equal(barLabel(threat), notation);
    assert.equal(whiteShare(threat), share);
    assert.equal(whiteShare(terminal), share);
    assert.equal(scoreLabel(terminal), side + " wins by checkmate");
  }
});
