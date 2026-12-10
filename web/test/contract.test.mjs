import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { matchesFeedbackScope } from "../src/feedback.ts";

const examples = JSON.parse(readFileSync(new URL("../../api/fixtures/responses.json", import.meta.url), "utf8"));

test("the shared blind prompt carries only the position and allowed actions", () => {
  assert.deepEqual(Object.keys(examples.blind).sort(), ["actions", "fen", "id", "side"]);
  assert.deepEqual(examples.blind.actions, ["move", "reveal"]);
  assert.ok(examples.blind.fen.includes(" w "));
  assert.equal(examples.blind.side, "white");
});

test("feedback for a training occurrence cannot open on a new occurrence or in review", () => {
  assert.deepEqual(Object.keys(examples.feedback).sort(), [
    "attemptId", "betterLine", "betterSAN", "dueOccurrenceId", "explanation", "nextDueDate", "playedLine", "playedSAN", "ply", "replySource",
    "sourceGameId", "verdict",
  ]);
  assert.equal(examples.feedback.playedSAN.length, examples.feedback.playedLine.length);
  assert.equal(examples.feedback.betterSAN.length, examples.feedback.betterLine.length);
  assert.equal(matchesFeedbackScope(examples.feedback, "d1", "a1"), true);
  assert.equal(matchesFeedbackScope(examples.feedback, "d2", "a1"), false);
  assert.equal(matchesFeedbackScope(examples.feedback, "d1", "a2"), false);
  assert.equal(matchesFeedbackScope(examples.feedback), false);
  const reviewFeedback = { ...examples.feedback, dueOccurrenceId: null };
  assert.equal(matchesFeedbackScope(reviewFeedback, undefined, "a1"), true);
  assert.equal(matchesFeedbackScope(reviewFeedback, "d1", "a1"), false);
});

test("shared startup and job examples preserve optional fields as explicit nulls", () => {
  assert.deepEqual(Object.keys(examples.status).sort(), ["engineAvailable", "timezone", "username", "version"]);
  assert.equal(examples.status.username, null);
  assert.equal(examples.pending.total, null);
  assert.equal(examples.pending.error, null);
  assert.equal(examples.failed.error.retryable, true);
});
