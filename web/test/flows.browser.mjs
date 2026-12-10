import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { after, before, test } from "node:test";
import { chromium } from "playwright-core";

const origin = "http://127.0.0.1:8787";
const fixtures = JSON.parse(readFileSync(new URL("../../api/fixtures/responses.json", import.meta.url), "utf8"));
const pgn = readFileSync(new URL("../../api/fixtures/white.pgn", import.meta.url), "utf8");
const game = {
  id: "browser-demo", white: "North", black: "South", result: "1-0", playerColor: "white",
  playedAt: null, timeClass: null, timeControl: "600+5", rated: null, rating: null,
  source: "pgn", reviewStatus: "unreviewed", pgn,
  initialFen: "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1",
  moves: [
    { ply: 1, uci: "e2e4", san: "e4", fen: "rnbqkbnr/pppppppp/8/8/4P3/8/PPPP1PPP/RNBQKBNR b KQkq e3 0 1" },
    { ply: 2, uci: "e7e5", san: "e5", fen: "rnbqkbnr/pppp1ppp/8/4p3/4P3/8/PPPP1PPP/RNBQKBNR w KQkq e6 0 2" },
  ],
};
let browser;

before(async () => {
  browser = await chromium.launch({ channel: process.env.CHESSLAB_BROWSER_CHANNEL || "chrome", chromiumSandbox: true });
});
after(async () => browser?.close());

async function pageWithAPI(t, handler) {
  const page = await browser.newPage({ viewport: { width: 1140, height: 900 } });
  page.setDefaultTimeout(10000);
  t.after(() => page.close());
  await page.route(`${origin}/**`, async (route) => {
    const request = route.request();
    const { pathname } = new URL(request.url());
    const reply = (json, status = 200) => route.fulfill({ status, json });
    if (pathname === "/api/v1/status") return reply(fixtures.status);
    if (pathname === "/api/v1/jobs") return reply({ items: [] });
    if (pathname.startsWith("/api/v1/")) return handler(pathname, request, reply);
    if (/^\/assets\/[\w.-]+$/.test(pathname)) {
      return route.fulfill({ path: fileURLToPath(new URL(`../dist${pathname}`, import.meta.url)) });
    }
    return route.fulfill({ path: fileURLToPath(new URL("../dist/index.html", import.meta.url)) });
  });
  return page;
}

test("PGN import opens replay, preserves the selected position on refresh and flips orientation", async (t) => {
  let imported = false;
  let submitted;
  const page = await pageWithAPI(t, (path, request, reply) => {
    if (path === "/api/v1/games") return reply({ ...fixtures.emptyGames, total: Number(imported), items: imported ? [game] : [] });
    if (path === "/api/v1/imports/pgn") {
      imported = true;
      submitted = request.postDataJSON();
      return reply({ gameId: game.id, existing: false });
    }
    if (path === `/api/v1/games/${game.id}`) return reply(game);
    return reply(fixtures.failed.error, 404);
  });

  await page.goto(origin);
  await page.getByText("No saved games").waitFor();
  await page.getByLabel("Game notation").fill(pgn);
  await page.getByRole("button", { name: "Import game", exact: true }).click();
  await page.getByRole("heading", { name: /North.*South/ }).waitFor();
  assert.equal(submitted.pgn, pgn.trim());
  assert.ok(await page.getByText("10 min + 5 sec", { exact: false }).first().isVisible());

  await page.getByRole("button", { name: "e2, white pawn" }).click();
  await page.getByRole("button", { name: "e4, empty" }).click();
  await page.getByRole("button", { name: "e4, white pawn" }).waitFor();
  await page.reload();
  await page.getByRole("button", { name: "e4, white pawn" }).waitFor();
  await page.getByRole("button", { name: "Flip board" }).click();
  await page.getByRole("group", { name: "Chessboard, black at bottom" }).waitFor();
  const source = await page.getByRole("button", { name: "e7, black pawn" }).boundingBox();
  const destination = await page.getByRole("button", { name: "e5, empty" }).boundingBox();
  assert.ok(source && destination);
  await page.mouse.move(source.x + source.width / 2, source.y + source.height / 2);
  await page.mouse.down();
  await page.mouse.move(destination.x + destination.width / 2, destination.y + destination.height / 2, { steps: 5 });
  await page.locator('[data-square="e5"].drop-square').waitFor();
  await page.mouse.up();
  await page.getByRole("button", { name: "e5, black pawn" }).waitFor();
});

test("refresh replaces a stale practice occurrence and the new one stays blind", async (t) => {
  let queueReads = 0;
  const attempts = [];
  const page = await pageWithAPI(t, (path, request, reply) => {
    if (path === "/api/v1/practice/due") return reply({
      items: [{ promptId: "p1", exerciseId: "e1", occurrenceId: `d${++queueReads}`, dueDate: "2026-12-10" }],
    });
    if (path === "/api/v1/prompts/p1") return reply(fixtures.blind);
    if (path === "/api/v1/prompts/p1/attempts") {
      const attempt = request.postDataJSON();
      attempts.push(attempt);
      return attempt.dueOccurrenceId === "d1"
        ? reply({ code: "conflict", message: "This state has changed.", retryable: false }, 409)
        : reply({ ...fixtures.feedback, attemptId: "d2-answer", dueOccurrenceId: "d2" });
    }
    return reply(fixtures.failed.error, 404);
  });

  await page.goto(`${origin}/practice`);
  await page.getByRole("button", { name: "Reveal answer" }).click();
  await page.getByRole("button", { name: "Refresh practice queue" }).click();
  await page.getByRole("button", { name: "Reveal answer" }).waitFor();
  assert.equal(await page.getByText(fixtures.feedback.explanation).count(), 0);

  await page.getByRole("button", { name: "e1, white rook" }).click();
  await page.getByRole("button", { name: "e8, empty" }).click();
  await page.getByText(fixtures.feedback.explanation).waitFor();
  assert.equal(attempts[1].move, "e1e8");
  assert.deepEqual(attempts.map(({ dueOccurrenceId }) => dueOccurrenceId), ["d1", "d2"]);
  await page.getByRole("button", { name: "Finish practice" }).click();
  await page.getByText("No exercises due").waitFor();
});

test("saved exercises are visible before they are due and can be played out", async (t) => {
  const fen = "7k/8/5K2/8/8/8/8/5Q2 w - - 0 1";
  const reply = { ply: 2, uci: "h8h7", san: "Kh7", fen: "8/7k/5K2/8/8/8/6Q1/8 w - - 2 2" };
  const goal = { kind: "mate", moves: 2 };
  const view = { id: "drill1", version: 0, fen, goal, line: [] };
  let completedUndos = 0;
  const page = await pageWithAPI(t, (path, request, respond) => {
    if (path === "/api/v1/practice/due") return respond({ items: [] });
    if (path === "/api/v1/exercises") return respond({ items: [
      { id: "e1", momentId: "p1", gameId: "g1", white: "River", black: "Alder", ply: 0, dueDate: "2026-12-11" },
    ] });
    if (path === "/api/v1/prompts/p1") return respond({ ...fixtures.blind, fen, actions: ["move", "reveal", "play_out"] });
    if (path === "/api/v1/prompts/p1/attempts") return respond({
      code: "engine_unavailable", message: "The engine stopped. Retry the move.", retryable: true,
    }, 503);
    if (path === "/api/v1/prompts/p1/drills") {
      const input = request.postDataJSON();
      assert.equal(input.mode, "retry");
      if (input.resumeRetryId) {
        assert.equal(input.resumeRetryId, "older-retry");
        return respond({ ...view, id: "older-retry" });
      }
      return respond(view);
    }
    if (path === "/api/v1/prompts/p1/drills/drill1/steps") {
      const input = request.postDataJSON();
      const first = { ply: 1, uci: "f1g2", san: "Qg2", fen: "7k/8/5K2/8/8/8/6Q1/8 b - - 1 1" };
      if (input.action === "undo") {
        if (input.version === 1) return respond({ ...view, version: 2, undoCount: 1 });
        assert.equal(input.version, 4);
        completedUndos++;
        if (completedUndos === 1 || input.discardRetryId) {
          if (input.discardRetryId) assert.equal(input.discardRetryId, "older-retry");
          return respond({ ...view, id: "rewound", fen: reply.fen, line: [first, reply], undoCount: 2 });
        }
        return respond({ code: "retry_in_progress", message: "An unfinished retry is open.", retryable: false, retryId: "older-retry" }, 409);
      }
      if (input.move === "f1g2") return respond({ ...view, version: input.version + 1, fen: reply.fen, line: [first, reply] });
      assert.equal(input.version, 3);
      assert.equal(input.move, "g2g7");
      const last = { ply: 3, uci: "g2g7", san: "Qg7#", fen: "8/6Qk/5K2/8/8/8/8/8 b - - 3 2" };
      return respond({ ...view, version: 4, fen: last.fen, line: [first, reply, last], feedback: {
        ...fixtures.feedback, dueOccurrenceId: null, nextDueDate: null, explanation: "You delivered checkmate.",
        drill: { id: view.id, version: 4, goal, line: [first, reply, last], undoCount: 1 },
      } });
    }
    return respond(fixtures.failed.error, 404);
  });
  await page.goto(origin + "/practice");
  await page.getByRole("heading", { name: "No exercises due" }).waitFor();
  await page.getByRole("link", { name: "River vs. Alder" }).waitFor();
  await page.getByRole("button", { name: "Practice now" }).click();
  await page.getByRole("button", { name: "Play it out" }).click();
  await page.getByText("Deliver mate in 2 moves").waitFor();
  await page.getByRole("button", { name: "f1, white queen" }).click();
  await page.getByRole("button", { name: "g2, empty" }).click();
  await page.getByRole("button", { name: "h7, black king" }).waitFor();
  assert.equal(await page.getByRole("region", { name: "Attempt feedback" }).count(), 0);
  await page.getByRole("button", { name: "Undo last turn" }).click();
  await page.getByRole("button", { name: "f1, white queen" }).waitFor();
  await page.getByRole("button", { name: "f1, white queen" }).click();
  await page.getByRole("button", { name: "g2, empty" }).click();
  await page.getByRole("button", { name: "h7, black king" }).waitFor();
  await page.getByRole("button", { name: "g2, white queen" }).click();
  await page.getByRole("button", { name: "g7, empty" }).click();
  await page.getByText("You delivered checkmate.").waitFor();
  await page.getByRole("button", { name: "Undo last turn" }).click();
  await page.getByRole("button", { name: "Back to graded attempt" }).click();
  await page.getByText("You delivered checkmate.").waitFor();
  await page.getByRole("button", { name: "Undo last turn" }).click();
  await page.getByRole("button", { name: "Resume existing retry" }).click();
  await page.getByRole("button", { name: "f1, white queen" }).waitFor();
  await page.getByRole("button", { name: "Back to single move" }).click();
  await page.getByRole("button", { name: "f1, white queen" }).click();
  await page.getByRole("button", { name: "g2, empty" }).click();
  await page.getByText("The engine stopped. Retry the move.").waitFor();
  await page.getByRole("button", { name: "Back to graded attempt" }).click();
  assert.ok(await page.getByRole("button", { name: "Retry position" }).isEnabled());
  await page.getByRole("button", { name: "Undo last turn" }).click();
  await page.getByRole("button", { name: "Discard retry and undo" }).click();
  await page.getByRole("button", { name: "g2, white queen" }).waitFor();
  assert.equal(await page.getByRole("region", { name: "Attempt feedback" }).count(), 0);
  await page.getByRole("button", { name: "Back to graded attempt" }).click();
  await page.getByText("You delivered checkmate.").waitFor();
});

test("replay can start a full rated continuation from the selected ply", async (t) => {
  const state = { id: "play-demo", gameId: game.id, startPly: 1, version: 0, playerColor: "white",
    playerRating: 1500, targetRating: 2100, engineRating: 2100, fen: game.moves[1].fen, line: [game.moves[1]], result: "*" };
  const page = await pageWithAPI(t, (path, request, respond) => {
    if (path === `/api/v1/games/${game.id}`) return respond(game);
    if (path === "/api/v1/play") {
      const source = request.postDataJSON();
      assert.equal(source.gameId, game.id);
      assert.equal(source.ply, 1);
      return respond(state);
    }
    if (path === "/api/v1/play/play-demo") return respond(state);
    if (path === "/api/v1/play/play-demo/turns") return respond({ ...state, version: 1, result: "0-1", endReason: "resignation" });
    return respond(fixtures.failed.error, 404);
  });
  await page.goto(origin + `/games/${game.id}?ply=1`);
  await page.getByRole("link", { name: "Play vs. Stockfish" }).click();
  await page.getByText("You 1500 · Stockfish 2100").waitFor();
  await page.getByRole("button", { name: "e5, black pawn" }).waitFor();
  await page.getByRole("button", { name: "Resign" }).click();
  await page.getByText("You resigned.").waitFor();
});

test("restore forwards identical backup bytes and the token from the preview", async (t) => {
  const backup = '{ "version": 1, "data": {} }\n';
  const bodies = [];
  let token;
  const page = await pageWithAPI(t, (path, request, reply) => {
    if (path === "/api/v1/restore/preview") {
      bodies.push(request.postData());
      return reply({ token: "exact-package", counts: { games: 2 } });
    }
    if (path === "/api/v1/restore") {
      bodies.push(request.postData());
      token = request.headers()["x-restore-token"];
      return reply({ counts: { games: 2 } });
    }
    return reply(fixtures.failed.error, 404);
  });
  await page.goto(`${origin}/settings`);
  await page.locator('input[type="file"]').setInputFiles({
    name: "backup.json", mimeType: "application/json", buffer: Buffer.from(backup),
  });
  await page.getByRole("heading", { name: "Restore preview" }).waitFor();
  await page.getByRole("button", { name: "Restore backup" }).click();
  await page.getByText("Backup restored.").waitFor();
  assert.deepEqual(bodies, [backup, backup]);
  assert.equal(token, "exact-package");
});
