import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { after, before, test } from "node:test";
import { variationPositions } from "../src/chess.ts";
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
  const page = await browser.newPage({ viewport: { width: 1140, height: 900 }, colorScheme: process.env.CHESSLAB_COLOR_SCHEME || "light" });
  page.setDefaultTimeout(10000);
  t.after(() => page.close());
  await page.route(`${origin}/**`, async (route) => {
    const request = route.request();
    const { pathname } = new URL(request.url());
    const reply = (json, status = 200) => route.fulfill({ status, json });
    if (pathname === "/api/v1/openings/games") return reply({ items: [] });
    if (pathname === "/api/v1/openings/progress") return reply({ today: "2026-12-11", cards: {}, choices: {} });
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

test("theme follows the system until overridden and restores the choice on reload", async (t) => {
  const page = await pageWithAPI(t, (path, _request, reply) => {
    if (path === "/api/v1/games") return reply(fixtures.emptyGames);
    return reply(fixtures.failed.error, 404);
  });
  await page.emulateMedia({ colorScheme: "dark" });
  await page.goto(origin + "/games");
  const theme = page.getByRole("combobox", { name: "Theme", exact: true });
  const background = () => page.locator("html").evaluate((el) => getComputedStyle(el).backgroundColor);
  assert.equal(await theme.inputValue(), "system");
  const dark = await background();
  await page.emulateMedia({ colorScheme: "light" });
  const light = await background();
  assert.notEqual(light, dark);
  await theme.selectOption("dark");
  await page.reload();
  assert.equal(await theme.inputValue(), "dark");
  assert.equal(await background(), dark);
  await page.getByRole("link", { name: "Settings" }).click();
  await page.getByRole("heading", { name: "Settings", exact: true }).waitFor();
  await fits(page, "settings-dark");
  await page.emulateMedia({ colorScheme: "dark" });
  await theme.selectOption("light");
  assert.equal(await background(), light);
  await theme.selectOption("system");
  assert.equal(await background(), dark);
  await page.reload();
  assert.equal(await theme.inputValue(), "system");
});

test("the rating chart shows changes, responds to hover and repaints on theme changes", async (t) => {
  const coverage = { gameCount: 2, reviewedCount: 1, missingRatingCount: 0, themes: [] };
  const page = await pageWithAPI(t, (path, _request, reply) => {
    if (path === "/api/v1/practice/set") return reply({ profile: null });
    if (path === "/api/v1/progress/rapid") return reply({
      recent: coverage, previous: coverage, firstTry: { correct: 0, total: 0 },
      ratings: [1210, 1218, 1214, 1225, 1235, 1224, 1228, 1238, 1250].map((rating, i) =>
        ({ gameId: String(i), playedAt: `2026-12-0${i + 1}T12:00:00Z`, rating })),
    });
    return reply(fixtures.failed.error, 404);
  });
  await page.goto(origin + "/progress");
  const theme = page.getByRole("combobox", { name: "Theme", exact: true });
  const chart = page.locator(".rating-chart canvas");
  await chart.waitFor();
  const pixels = () => chart.evaluate(async (canvas) => {
    await new Promise(requestAnimationFrame);
    return canvas.toDataURL();
  });
  await theme.selectOption("light");
  await fits(page, "ratings-light");
  assert.match(await page.locator(".rating-summary").innerText(), /\+40 since/);
  assert.equal(await chart.getAttribute("aria-label"), "Rapid rating from 1210 to 1250");
  const light = await pixels();
  await chart.hover();
  await fits(page, "ratings-hover");
  assert.ok(await pixels() !== light);
  await page.mouse.move(0, 0);
  await theme.selectOption("dark");
  await fits(page, "ratings-dark");
  assert.ok(await pixels() !== light);
  await theme.selectOption("light");
  assert.ok(await pixels() === light);
});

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

  await page.addInitScript(() => localStorage.setItem("chesslab.lastRefresh", "invalid"));
  await page.goto(origin + "/games");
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
  const flip = page.getByRole("button", { name: "Flip board" });
  const next = page.getByRole("button", { name: "Next move", exact: true });
  assert.equal(await next.evaluate((button) => button.disabled), true);
  await flip.press("Home");
  await page.getByText("Starting position", { exact: true }).waitFor();
  assert.equal(new URL(page.url()).searchParams.has("ply"), false);
  await flip.press("Shift+ArrowRight");
  assert.equal(new URL(page.url()).searchParams.get("ply"), "1");
  await flip.press("End");
  assert.equal(new URL(page.url()).searchParams.get("ply"), "2");
});

test("Learning groups opening lessons and practice and can replay a line from memory", async (t) => {
  const page = await pageWithAPI(t, (path, _request, reply) => {
    if (path === "/api/v1/practice/set") return reply({ focus: null, focusGames: 0, items: [] });
    if (path === "/api/v1/practice/due" || path === "/api/v1/exercises") return reply({ items: [] });
    return reply(fixtures.failed.error, 404);
  });

  await page.goto(`${origin}/practice`);
  const learning = page.getByRole("navigation", { name: "Learning" });
  assert.equal(await learning.getByRole("link", { name: "Practice" }).getAttribute("aria-current"), "page");
  await learning.getByRole("link", { name: "Openings" }).click();
  await page.getByRole("link", { name: /London System/ }).waitFor();
  await page.getByRole("link", { name: /Sicilian Defence/ }).waitFor();
  await page.getByRole("link", { name: /Caro-Kann Defence/ }).click();
  const board = page.getByRole("group", { name: "Chessboard, black at bottom" });
  const guide = page.getByRole("region", { name: "Opening guide" });
  await board.getByRole("button", { name: "e4, white pawn" }).waitFor();
  await guide.getByText("Prepare a pawn-supported challenge to White’s center.").waitFor();

  await board.getByRole("button", { name: "d7, black pawn" }).click();
  await board.getByRole("button", { name: "d5, empty" }).click();
  await guide.getByText("That move is outside this line.", { exact: false }).waitFor();
  await page.getByRole("button", { name: "Show move" }).click();
  await guide.getByText("c7 to c6", { exact: false }).waitFor();

  const turns = [
    ["c7, black pawn", "c6, empty", "d4, white pawn"],
    ["d7, black pawn", "d5, empty", "c3, white knight"],
    ["d5, black pawn", "e4, white pawn", "e4, white knight"],
    ["c8, black bishop", "f5, empty", "g3, white knight"],
    ["f5, black bishop", "g6, empty"],
  ];
  for (const [from, to, reply] of turns) {
    await board.getByRole("button", { name: from }).click();
    await board.getByRole("button", { name: to }).click();
    if (reply) await board.getByRole("button", { name: reply }).waitFor();
  }
  await guide.getByRole("heading", { name: "Line complete" }).waitFor();
  await page.getByRole("button", { name: "Practice from memory" }).click();
  await guide.getByRole("heading", { name: "Recall the next move" }).waitFor();
  assert.equal(await guide.getByText("Prepare a pawn-supported challenge to White’s center.").count(), 0);
  await page.getByRole("button", { name: "Show hint" }).click();
  await guide.getByText("Prepare a pawn-supported challenge to White’s center.").waitFor();
  await board.getByRole("button", { name: "c7, black pawn" }).click();
  await board.getByRole("button", { name: "c6, empty" }).click();
  await board.getByRole("button", { name: "d4, white pawn" }).waitFor();
  await learning.getByRole("link", { name: "Practice" }).click();
  await page.getByRole("heading", { name: "Practice", exact: true }).waitFor();
  await learning.getByRole("link", { name: "Openings" }).click();
  await board.getByRole("button", { name: "c6, black pawn" }).waitFor();
  await page.getByRole("combobox", { name: "Variation" }).selectOption("advance");
  await guide.getByRole("heading", { name: "Recall the next move" }).waitFor();
  await page.setViewportSize({ width: 360, height: 780 });
  await fits(page, "opening-lesson");
  await board.getByRole("button", { name: "e4, white pawn" }).waitFor();
  await page.getByRole("link", { name: "All openings" }).click();
  await page.getByRole("link", { name: /Queen’s Gambit/ }).click();
  await page.getByRole("group", { name: "Chessboard, white at bottom" }).waitFor();
  const variation = page.getByRole("combobox", { name: "Variation" });
  assert.equal(await variation.inputValue(), "accepted");
  await variation.selectOption("declined");
  assert.equal(await variation.inputValue(), "declined");
  await page.getByRole("button", { name: "Explore", exact: true }).click();
  await page.getByRole("button", { name: "Next move" }).click();
  await page.getByRole("button", { name: "Next move" }).click();
  await page.getByRole("button", { name: "Practice from here" }).click();
  await guide.getByRole("heading", { name: "Recall the next move" }).waitFor();
  await page.getByRole("button", { name: "Random opponent" }).click();
  assert.equal(await variation.count(), 0);
  await page.getByRole("link", { name: /Play it out vs/ }).waitFor();
  await learning.getByRole("link", { name: "Practice" }).click();
  await page.getByRole("heading", { name: "No exercises due" }).waitFor();
});

test("daily openings hide legal hints and record assisted answers", async (t) => {
  const page = await pageWithAPI(t, (path, _request, reply) => {
    if (path === "/api/v1/practice/set") return reply({ items: [] });
    if (path === "/api/v1/practice/due" || path === "/api/v1/exercises") return reply({ items: [] });
    return reply(fixtures.failed.error, 404);
  });
  await page.goto(origin + "/learning/openings");
  await page.getByRole("button", { name: "Start training" }).click();
  await page.getByRole("button", { name: "Show move" }).click();
  const saved = page.waitForRequest((req) => req.url().endsWith("/openings/progress") && req.method() === "POST");
  await page.getByRole("button", { name: "d2, white pawn" }).click();
  assert.equal(await page.locator(".legal-move").count(), 0);
  await page.getByRole("button", { name: "d4, empty" }).click();
  assert.equal((await saved).postDataJSON().grade, "hint");
  await page.getByRole("button", { name: "Continue", exact: true }).click();
  await page.getByText(/Position 2 of 12/).waitFor();
});

test("scheduled practice preserves its grade and reopens blind at the next occurrence", async (t) => {
  let stale = true;
  let solved = false;
  let nextDay = false;
  const attempts = [];
  const grading = Promise.withResolvers();
  t.after(grading.resolve);
  const page = await pageWithAPI(t, async (path, request, reply) => {
    if (path === "/api/v1/legal-moves") return reply(["e1e8"]);
    if (path === "/api/v1/practice/due") {
      if (solved && !nextDay) return reply({ items: [] });
      return reply({ items: [{ promptId: "p1", exerciseId: "e1", occurrenceId: nextDay ? "d3" : stale ? "d1" : "d2",
        dueDate: nextDay ? "2026-12-11" : "2026-12-10" }] });
    }
    if (path === "/api/v1/exercises") return reply({ items: [{ id: "e1", momentId: "p1", gameId: "g1",
      white: "River", black: "Alder", ply: 0, dueDate: solved ? "2026-12-11" : "2026-12-10" }] });
    if (path === "/api/v1/practice/set") return reply({ focus: null, focusGames: 0, items: [{ promptId: "p2", theme: null }] });
    if (path === "/api/v1/prompts/p1") return reply(fixtures.blind);
    if (path === "/api/v1/prompts/p2") return reply({ ...fixtures.blind, id: "p2" });
    if (path === "/api/v1/prompts/p1/attempts") {
      const attempt = request.postDataJSON();
      attempts.push(attempt);
      if (attempt.dueOccurrenceId === "d1") {
        stale = false;
        return reply({ code: "conflict", message: "This state has changed.", retryable: false }, 409);
      }
      if (attempt.mode === "retry") return reply({ ...fixtures.feedback, attemptId: "extra-answer", dueOccurrenceId: null, nextDueDate: null });
      await grading.promise;
      solved = true;
      return reply({ ...fixtures.feedback, attemptId: "d2-answer", dueOccurrenceId: "d2" });
    }
    return reply(fixtures.failed.error, 404);
  });

  await page.goto(`${origin}/practice`);
  await page.getByRole("button", { name: "Reveal answer" }).click();
  await page.getByRole("button", { name: "Refresh practice queue" }).click();
  await page.getByRole("button", { name: "Reveal answer" }).waitFor();
  assert.equal(await page.getByText(fixtures.feedback.explanation).count(), 0);

  await page.getByRole("button", { name: "e1, white rook" }).click();
  assert.equal(await page.locator(".legal-move, .legal-capture").count(), 0);
  await page.locator('[data-square="e4"]').click({ button: "right" });
  await page.locator(".marked-square").waitFor();
  await page.getByRole("button", { name: "e8, empty" }).click();
  await page.getByText("Checking your move…").waitFor();
  await page.getByRole("button", { name: "Start practice set" }).click();
  await page.getByRole("heading", { name: "Your practice set", exact: true }).waitFor();
  grading.resolve();
  await page.getByRole("button", { name: "Back to practice" }).click();
  await page.getByText(fixtures.feedback.explanation).waitFor();
  const feedback = page.getByRole("region", { name: "Attempt feedback" });
  await feedback.getByText("Correct on the first try", { exact: true }).waitFor();
  await feedback.locator('time[datetime="2026-12-11"]').waitFor();
  await page.locator('section[aria-labelledby="saved-exercises"] time[datetime="2026-12-11"]').waitFor();
  assert.equal(await feedback.getByRole("link", { name: "Open source game" }).getAttribute("href"), "/games/g1?ply=0");
  assert.equal(attempts[1].move, "e1e8");
  assert.deepEqual(attempts.map(({ dueOccurrenceId }) => dueOccurrenceId), ["d1", "d2"]);

  await page.getByRole("button", { name: "Retry position" }).click();
  await page.getByRole("button", { name: "e1, white rook" }).click();
  await page.locator('[data-square="e8"] .legal-move').waitFor();
  await page.getByRole("button", { name: "e8, empty" }).click();
  await feedback.getByText("Correct", { exact: true }).waitFor();
  assert.equal(attempts[2].mode, "retry");
  assert.equal(attempts[2].dueOccurrenceId, undefined);
  assert.equal(await feedback.locator("time").count(), 0);
  await page.getByRole("button", { name: "Back to graded attempt" }).click();
  await feedback.getByText("Correct on the first try", { exact: true }).waitFor();
  await feedback.locator('time[datetime="2026-12-11"]').waitFor();

  await page.getByRole("button", { name: "Finish practice" }).click();
  await page.getByText("No exercises due").waitFor();
  await page.reload();
  await page.getByText("No exercises due").waitFor();
  await page.locator('section[aria-labelledby="saved-exercises"] time[datetime="2026-12-11"]').waitFor();

  nextDay = true;
  await page.reload();
  await page.getByRole("button", { name: "Reveal answer" }).waitFor();
  assert.equal(await feedback.count(), 0);
});

test("a personalized practice set plays blind and saves only on request", async (t) => {
  const exercises = [];
  const attempts = [];
  const firstSave = Promise.withResolvers();
  const lastSave = Promise.withResolvers();
  t.after(() => { firstSave.resolve(); lastSave.resolve(); });
  let saveAttempts = 0;
  const page = await pageWithAPI(t, async (path, request, reply) => {
    if (path === "/api/v1/practice/due") return reply({ items: [] });
    if (path === "/api/v1/practice/set") return reply({ focus: "Spotting threats", focusGames: 2, items: [
      { promptId: "p1", theme: "Spotting threats" }, { promptId: "p2", theme: "Spotting threats" },
      { promptId: "p3", theme: "Spotting threats" },
    ] });
    if (path === "/api/v1/exercises") {
      if (request.method() === "POST") {
        const { momentId } = request.postDataJSON();
        saveAttempts++;
        if (saveAttempts === 1 || momentId === "p3") {
          await (momentId === "p3" ? lastSave.promise : firstSave.promise);
          return reply({ code: "save_failed", message: "Could not save this position.", retryable: true }, 500);
        }
        assert.equal(momentId, "p1");
        const exercise = { id: "e1", momentId, dueDate: "2026-12-11" };
        exercises.push({ ...exercise, gameId: "g1", white: "River", black: "Alder", ply: 0 });
        return reply(exercise);
      }
      return reply({ items: exercises });
    }
    if (path === "/api/v1/prompts/p1" || path === "/api/v1/prompts/p3") return reply({ ...fixtures.blind, id: path.split("/").at(-1) });
    if (path === "/api/v1/prompts/p2") return reply({ code: "not_found", message: "Prompt unavailable.", retryable: false }, 404);
    if (path === "/api/v1/prompts/p1/attempts" || path === "/api/v1/prompts/p3/attempts") {
      const attempt = request.postDataJSON();
      attempts.push(attempt);
      return reply({ ...fixtures.feedback, verdict: "revealed", dueOccurrenceId: null, nextDueDate: null });
    }
    return reply(fixtures.failed.error, 404);
  });

  await page.goto(`${origin}/practice`);
  await page.getByRole("heading", { name: "No exercises due" }).waitFor();
  await page.getByText("came up in 2 of your recent games", { exact: false }).waitFor();
  await page.getByRole("button", { name: "Start practice set" }).click();
  await page.getByText("Position 1 of 3").waitFor();
  const feedback = page.getByRole("region", { name: "Attempt feedback" });
  assert.equal(await feedback.count(), 0);
  await page.getByRole("button", { name: "Reveal answer" }).click();
  await feedback.getByText("Answer revealed").waitFor();
  assert.equal(attempts[0].mode, "retry");
  assert.equal(attempts[0].dueOccurrenceId, undefined);
  assert.equal(exercises.length, 0);

  await page.getByRole("button", { name: "Save to practice", exact: true }).click();
  assert.ok(await page.getByRole("button", { name: "Next position" }).isDisabled());
  assert.ok(await page.getByRole("button", { name: "Back to practice" }).isDisabled());
  firstSave.resolve();
  await page.getByRole("alert").getByText("Could not save this position.").waitFor();
  await page.getByRole("button", { name: "Save to practice", exact: true }).click();
  await page.getByRole("button", { name: "Saved to practice", exact: true }).waitFor();
  await page.getByRole("button", { name: "Next position" }).click();
  await page.getByRole("heading", { name: "Position unavailable" }).waitFor();
  await page.getByRole("button", { name: "Skip position" }).click();
  await page.getByText("Position 3 of 3").waitFor();
  await page.locator(".board button:focus").waitFor();
  await page.getByRole("button", { name: "Reveal answer" }).waitFor();
  assert.equal(await feedback.count(), 0);
  await page.getByRole("button", { name: "Reveal answer" }).click();
  await feedback.getByText("Answer revealed").waitFor();
  const finish = page.getByRole("button", { name: "Finish practice set" });
  await page.getByRole("button", { name: "Save to practice", exact: true }).click();
  assert.ok(await finish.isDisabled());
  lastSave.resolve();
  await page.getByRole("alert").getByText("Could not save this position.").waitFor();
  await finish.click();
  await page.getByRole("heading", { name: "No exercises due" }).waitFor();
  await page.getByRole("link", { name: "River vs. Alder" }).waitFor();
  assert.equal(exercises.length, 1);
  await page.getByText(/2 revealed · 0 assisted · 1 skipped/).waitFor();
});

test("open review reveals highlights without skipping, grading or completing unfinished practice", async (t) => {
  const path = "/api/v1/games/" + game.id;
  const moments = ["p1", "p2"].map((id, ply) => ({ id, promptId: id, ply, addressed: ply === 0 }));
  let writes = 0, prompts = 0, reveals = 0;
  const page = await pageWithAPI(t, (route, request, reply) => {
    if (request.method() !== "GET") writes++;
    if (route === path) return reply({ ...game, reviewStatus: "in_progress" });
    if (route === path + "/review") return reply({ gameId: game.id, complete: false, moments });
    if (route === path + "/review/summary") {
      assert.equal(new URL(request.url()).searchParams.get("reveal"), "true");
      reveals++;
      return reply({ ...fixtures.reviewSummary, gameId: game.id });
    }
    if (route === "/api/v1/prompts/p2") {
      prompts++;
      return reply(fixtures.blind);
    }
    return reply(fixtures.failed.error, 404);
  });
  await page.goto(origin + "/games/" + game.id);
  await page.getByRole("link", { name: "Open review" }).click();
  const practice = page.getByRole("button", { name: "Practice positions (1 left)" });
  await page.getByRole("button", { name: "Review full game" }).waitFor();
  assert.equal(prompts, 0);
  await practice.click();
  await page.getByRole("button", { name: "Reveal answer" }).waitFor();
  assert.equal(await page.getByRole("combobox", { name: "Position" }).inputValue(), "1");
  assert.equal(await page.locator(".review-overview").count(), 0);
  await page.getByRole("button", { name: "View game review" }).click();
  await page.getByRole("button", { name: "First key moment" }).waitFor();
  await page.reload();
  await page.getByRole("button", { name: "Review full game" }).waitFor();
  assert.equal(reveals, 3);
  assert.equal(writes, 0);
});

test("game review holds its position while saving and allows a failed save to be retried", async (t) => {
  const saving = Promise.withResolvers();
  t.after(saving.resolve);
  let saves = 0;
  const page = await pageWithAPI(t, async (path, request, reply) => {
    if (path === `/api/v1/games/${game.id}/review`) return reply({ gameId: game.id, complete: false,
      moments: ["p1", "p2"].map((id) => ({ id, promptId: id, ply: 0, addressed: true, attemptId: null,
        theme: null, useful: null, skipReason: null, exerciseId: null })) });
    if (path === "/api/v1/prompts/p1") return reply(fixtures.blind);
    if (path === "/api/v1/exercises") {
      assert.equal(request.postDataJSON().momentId, "p1");
      if (++saves === 1) {
        await saving.promise;
        return reply({ code: "save_failed", message: "Could not save this position.", retryable: true }, 500);
      }
      return reply({ id: "e1", momentId: "p1", dueDate: "2026-12-11" });
    }
    return reply(fixtures.failed.error, 404);
  });
  await page.goto(`${origin}/games/${game.id}/review`);
  await page.getByRole("button", { name: "Save to practice", exact: true }).click();
  assert.ok(await page.getByRole("combobox", { name: "Position" }).isDisabled());
  assert.ok(await page.getByRole("button", { name: "Next position" }).isDisabled());
  assert.ok(await page.getByRole("button", { name: "Finish review" }).isDisabled());
  saving.resolve();
  await page.getByRole("alert").getByText("Could not save this position.").waitFor();
  await page.getByRole("button", { name: "Save to practice", exact: true }).click();
  await page.getByRole("button", { name: "Saved to practice", exact: true }).waitFor();
  assert.equal(saves, 2);
});

test("returning from a scheduled drill retry restores its final board and grade", async (t) => {
  const fen = "7k/8/5K2/8/8/8/8/5Q2 w - - 0 1";
  const goal = { kind: "mate", moves: 2 };
  const view = { id: "scheduled-drill", version: 0, fen, goal, line: [] };
  const first = { ply: 1, uci: "f1g2", san: "Qg2", fen: "7k/8/5K2/8/8/8/6Q1/8 b - - 1 1" };
  const reply = { ply: 2, uci: "h8h7", san: "Kh7", fen: "8/7k/5K2/8/8/8/6Q1/8 w - - 2 2" };
  const last = { ply: 3, uci: "g2g7", san: "Qg7#", fen: "8/6Qk/5K2/8/8/8/8/8 b - - 3 2" };
  const grading = Promise.withResolvers();
  t.after(grading.resolve);
  const page = await pageWithAPI(t, async (path, request, respond) => {
    if (path === "/api/v1/practice/due") return respond({ items: [
      { promptId: "p1", exerciseId: "e1", occurrenceId: "d1", dueDate: "2026-12-10" },
    ] });
    if (path === "/api/v1/exercises") return respond({ items: [] });
    if (path === "/api/v1/practice/set") return respond({ focus: null, focusGames: 0, items: [{ promptId: "p2", theme: null }] });
    if (path === "/api/v1/prompts/p1") return respond({ ...fixtures.blind, fen, actions: ["move", "reveal", "play_out"] });
    if (path === "/api/v1/prompts/p2") return respond({ ...fixtures.blind, id: "p2" });
    if (path === "/api/v1/prompts/p1/drills") return respond(view);
    if (path === "/api/v1/prompts/p1/drills/scheduled-drill/steps") {
      const { move } = request.postDataJSON();
      if (move === first.uci) return respond({ ...view, version: 1, fen: reply.fen, line: [first, reply] });
      assert.equal(move, last.uci);
      await grading.promise;
      const line = [first, reply, last];
      const moves = line.map(({ uci }) => uci);
      const san = line.map((step) => step.san);
      const drill = { id: view.id, version: 2, goal, line };
      return respond({ ...drill, fen: last.fen, feedback: {
        ...fixtures.feedback, drill, playedLine: moves, playedSAN: san, betterLine: moves, betterSAN: san,
        explanation: "You delivered checkmate.",
      } });
    }
    return respond(fixtures.failed.error, 404);
  });

  const board = page.locator(".prompt-board");
  const finalQueen = board.locator('[data-square="g7"].last-move .piece-white');
  await page.goto(`${origin}/practice`);
  await board.getByRole("button", { name: "Play it out" }).click();
  await board.getByRole("button", { name: "f1, white queen" }).click();
  await board.getByRole("button", { name: "g2, empty" }).click();
  await board.getByRole("button", { name: "g2, white queen" }).click();
  await board.getByRole("button", { name: "g7, empty" }).click();
  await page.getByText("Stockfish is checking the continuation…").waitFor();
  await page.getByRole("button", { name: "Start practice set" }).click();
  grading.resolve();
  await page.getByRole("button", { name: "Back to practice" }).click();
  await finalQueen.waitFor();

  await board.getByRole("button", { name: "Retry position" }).click();
  await board.getByRole("button", { name: "f1, white queen" }).waitFor();
  await board.getByRole("button", { name: "Back to graded attempt" }).click();
  await finalQueen.waitFor();
  await board.getByText("Deliver mate in 2 moves").waitFor();
  await page.getByText("Correct on the first try", { exact: true }).waitFor();
  await page.getByRole("region", { name: "Attempt feedback" }).locator('time[datetime="2026-12-11"]').waitFor();

  const stronger = page.getByRole("region", { name: "Stronger continuation" });
  await stronger.getByRole("button", { name: "Next move in Stronger continuation" }).click();
  await stronger.getByText("Kh7", { exact: true }).waitFor();
  await page.getByRole("region", { name: /^Played/ }).getByText("Qg2", { exact: true }).waitFor();
  await stronger.getByRole("button", { name: "Previous move in Stronger continuation" }).click();
  await stronger.getByText("Qg2", { exact: true }).waitFor();
});

test("saved exercises are visible before they are due and can be played out", async (t) => {
  const fen = "7k/8/5K2/8/8/8/8/5Q2 w - - 0 1";
  const reply = { ply: 2, uci: "h8h7", san: "Kh7", fen: "8/7k/5K2/8/8/8/6Q1/8 w - - 2 2" };
  const goal = { kind: "mate", moves: 2 };
  const view = { id: "drill1", version: 0, fen, goal, line: [] };
  let completedUndos = 0;
  const attempts = [];
  const steps = [];
  const page = await pageWithAPI(t, (path, request, respond) => {
    if (path === "/api/v1/practice/due") return respond({ items: [] });
    if (path === "/api/v1/exercises") return respond({ items: [
      { id: "e1", momentId: "p1", gameId: "g1", white: "River", black: "Alder", ply: 0, dueDate: "2026-12-11" },
    ] });
    if (path === "/api/v1/prompts/p1") return respond({ ...fixtures.blind, fen, actions: ["move", "reveal", "play_out"] });
    if (path === "/api/v1/prompts/p1/attempts") {
      attempts.push(request.postDataJSON());
      return respond({ code: "engine_unavailable", message: "The engine stopped. Retry the move.", retryable: true }, 503);
    }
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
      if (input.version === 0) {
        steps.push(input);
        if (steps.length === 1) return respond({ code: "unavailable", message: "Retry this step.", retryable: true }, 503);
      }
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
  await page.getByText("Retry this step.").waitFor();
  await page.getByRole("button", { name: "Try again" }).click();
  await page.getByRole("button", { name: "h7, black king" }).waitFor();
  assert.equal(steps.length, 2);
  assert.ok(steps[0].requestId);
  assert.deepEqual(steps[1], steps[0]);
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
  await page.locator('.prompt-board [data-square="g7"].last-move .piece-white').waitFor();
  await page.getByRole("button", { name: "Undo last turn" }).click();
  await page.getByRole("button", { name: "Resume existing retry" }).click();
  await page.getByRole("button", { name: "f1, white queen" }).waitFor();
  await page.getByRole("button", { name: "Back to single move" }).click();
  await page.getByRole("button", { name: "f1, white queen" }).click();
  await page.getByRole("button", { name: "g2, empty" }).click();
  await page.getByText("The engine stopped. Retry the move.").waitFor();
  await page.getByRole("button", { name: "Try again" }).click();
  await page.getByText("The engine stopped. Retry the move.").waitFor();
  assert.equal(attempts.length, 2);
  assert.ok(attempts[0].requestId);
  assert.deepEqual(attempts[1], attempts[0]);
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
  let analyzed = false;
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
    if (path === "/api/v1/imports/pgn") {
      const body = request.postDataJSON();
      assert.equal(body.playerColor, "white");
      assert.ok(body.pgn.includes(`[FEN "${game.moves[0].fen}"]`));
      assert.ok(body.pgn.endsWith("1... e5 0-1"));
      return respond({ gameId: "saved", existing: false });
    }
    if (path === "/api/v1/games/saved/analysis" && request.method() === "POST") {
      analyzed = true;
      return respond({ jobId: "analysis" }, 202);
    }
    if (path === "/api/v1/games/saved") return respond({ ...game, id: "saved" });
    if (path === "/api/v1/play/play-demo") return respond(state);
    if (path === "/api/v1/play/play-demo/turns") return respond({ ...state, version: 1, result: "0-1", endReason: "resignation" });
    return respond(fixtures.failed.error, 404);
  });
  await page.goto(origin + `/games/${game.id}?ply=1`);
  await page.getByRole("link", { name: "Play vs. Stockfish" }).click();
  await page.getByText("You 1500 · Stockfish 2100").waitFor();
  await fits(page, "continuation");
  await page.getByRole("button", { name: "e5, black pawn" }).waitFor();
  await page.getByRole("button", { name: "Resign" }).click();
  await page.getByText("You resigned.").waitFor();
  await page.getByRole("button", { name: "Save and review" }).click();
  await page.waitForURL(origin + "/games/saved");
  assert.equal(analyzed, true);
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
    name: "backup-" + "a".repeat(90) + ".json", mimeType: "application/json", buffer: Buffer.from(backup),
  });
  await page.getByRole("heading", { name: "Restore preview" }).waitFor();
  await page.setViewportSize({ width: 320, height: 720 });
  await fits(page, "restore-small");
  await page.getByRole("button", { name: "Restore backup" }).click();
  await page.getByText("Backup restored.").waitFor();
  assert.deepEqual(bodies, [backup, backup]);
  assert.equal(token, "exact-package");
});

test("weakness examples lead to blind daily practice and refresh after feedback", async (t) => {
  let completed = false;
  const items = [{ promptId: "p1", theme: "Knight fork" }];
  const page = await pageWithAPI(t, (path, request, reply) => {
    if (path === "/api/v1/practice/due" || path === "/api/v1/exercises") return reply({ items: [] });
    if (path === "/api/v1/practice/set") return reply({
      focus: null, focusGames: 0, items,
      daily: { completed: Number(completed), date: "2026-12-11", items: completed ? [] : items },
      profile: { games: 4, previous: 2, unknown: 0, rows: [{
        theme: "Knight fork", games: 1, previous: 1, misses: 1, blunders: 1, attempts: 0, correct: 0,
        examples: [{ gameId: "g1", ply: 4, severity: "Blunder", miss: true }],
      }] },
    });
    if (path === "/api/v1/prompts/p1") return reply({ ...fixtures.blind, id: "p1" });
    if (path === "/api/v1/prompts/p1/attempts") {
      assert.equal(request.postDataJSON().mode, "retry");
      completed = true;
      return reply({ ...fixtures.feedback, verdict: "revealed", nextDueDate: null, dueOccurrenceId: null,
        classification: { severity: "Blunder", miss: true, loss: 0.4, themes: ["Knight fork"] } });
    }
    return reply(fixtures.failed.error, 404);
  });
  await page.setViewportSize({ width: 360, height: 760 });
  await page.goto(origin + "/progress");
  await page.getByText("↓ 25 pp").waitFor();
  await fits(page, "progress");
  await page.getByText("Knight fork", { exact: true }).click();
  assert.equal(await page.getByRole("link", { name: /Blunder/ }).getAttribute("href"), "/games/g1?ply=4");
  await page.getByRole("link", { name: "Daily practice" }).click();
  await page.getByRole("button", { name: "Start daily plan" }).waitFor();
  await fits(page, "daily");
  await page.getByRole("button", { name: "Start daily plan" }).click();
  await page.getByRole("heading", { name: "Today’s plan", level: 1 }).waitFor();
  await page.getByText("Position 1 of 1").waitFor();
  assert.equal(await page.getByText(/Knight fork/).first().isVisible(), false);
  await page.getByRole("button", { name: "Reveal answer" }).click();
  await page.getByText("Original move · Blunder · Miss").waitFor();
  await fits(page, "feedback");
  await page.setViewportSize({ width: 820, height: 900 });
  await fits(page, "feedback-tablet");
  await page.getByRole("button", { name: "Finish practice set" }).click();
  await page.getByText("1 of 1 complete").waitFor();
  await page.getByText(/0 incorrect · 1 revealed/).waitFor();
  await fits(page, "session-summary");
  await page.getByRole("button", { name: "Retry 1 position" }).click();
  await page.getByRole("button", { name: "Reveal answer" }).waitFor();
  assert.equal(await page.getByRole("region", { name: "Attempt feedback" }).count(), 0);
});

async function fits(page, name) {
  if (process.env.CHESSLAB_SCREENSHOTS) {
    await page.screenshot({ path: process.env.CHESSLAB_SCREENSHOTS + "/" + name + ".png", fullPage: true });
  }
  const issues = await page.evaluate(async () => {
    await document.fonts.ready;
    const problems = [];
    if (document.documentElement.scrollWidth > innerWidth) problems.push("page overflow");
    const groups = [
      ".header-inner", ".site-header nav", ".library", ".active-filters", ".library-filters", ".game-row",
      ".section-heading", ".action-row", ".review-toolbar", ".replay-layout", ".replay-controls",
      ".prompt-session", ".variations", ".variation-controls", ".settings-layout", ".restore-preview dl",
      ".theme-row", ".theme-row dl", ".pagination", ".promotion-options",
      ".opening-home", ".repertoire-row", ".opening-meter", ".book-footer", ".book-branches",
    ];
    for (const group of document.querySelectorAll(groups.join(","))) {
      const bounds = group.getBoundingClientRect();
      if (!bounds.width) continue;
      const boxes = [];
      for (const child of group.children) {
        const rect = child.getBoundingClientRect();
        if (!rect.width || !rect.height) continue;
        const label = (group.className || group.tagName) + " > " + (child.className || child.tagName);
        if (rect.left < bounds.left - 1 || rect.right > bounds.right + 1) problems.push(label + " exceeds parent");
        for (const other of boxes) {
          if (Math.min(other.right, rect.right) - Math.max(other.left, rect.left) > 1 &&
              Math.min(other.bottom, rect.bottom) - Math.max(other.top, rect.top) > 1) problems.push(label + " overlaps sibling");
        }
        boxes.push(rect);
      }
    }
    for (const element of document.querySelectorAll(".settings-panel, .feedback-panel, .analysis-panel, .replay-side, .daily-plan, .session-summary, .game-row-title, .report-table")) {
      if (element.clientWidth && element.scrollWidth > element.clientWidth + 1) problems.push(element.className + " overflow");
    }
    return problems;
  });
  assert.deepEqual(issues, [], name);
}

test("filters apply together and reset pagination across the library", async (t) => {
  let query;
  const page = await pageWithAPI(t, (path, request, reply) => {
    if (path === "/api/v1/games") {
      query = new URL(request.url()).searchParams;
      return reply({ ...fixtures.emptyGames, total: 21, limit: 20, items: [{ ...game, reviewStatus: "complete" }] });
    }
    return reply(fixtures.failed.error, 404);
  });
  await page.goto(origin + "/games");
  await page.getByRole("button", { name: "Next", exact: true }).click();
  await page.getByText("21–21 of 21").waitFor();
  const filters = page.locator(".filter-panel summary");
  assert.equal(await page.getByLabel("My color").isVisible(), false);
  await filters.click();
  await page.getByLabel("My color").selectOption("white");
  await page.getByLabel("Review", { exact: true }).selectOption("complete");
  await page.getByLabel("Result", { exact: true }).selectOption("win");
  await page.getByLabel("From (UTC)").fill("2026-01-05");
  await page.getByLabel("To (UTC)").fill("2026-01-04");
  await page.getByRole("alert").waitFor();
  const updated = page.waitForResponse((res) => res.url().includes("to=2026-02-01"));
  await page.getByLabel("To (UTC)").fill("2026-02-01");
  await updated;
  await page.getByText("1–20 of 21").waitFor();
  assert.deepEqual(Object.fromEntries(query), { limit: "20", offset: "0", reviewStatus: "complete", result: "win",
    playerColor: "white", from: "2026-01-05", to: "2026-02-01" });
  await fits(page, "library");
  await page.setViewportSize({ width: 320, height: 720 });
  await fits(page, "library-small");
  await filters.click();
  assert.equal(await page.getByLabel("My color").isVisible(), false);
  await fits(page, "library-collapsed");
  const removed = page.waitForRequest(req => req.url().includes("reviewStatus=complete") && !req.url().includes("playerColor"));
  await page.getByRole("button", { name: "Remove White" }).click();
  await removed;
  assert.equal(await page.getByRole("button", { name: "Remove Win" }).isVisible(), true);
  await page.getByRole("button", { name: "Clear filters" }).click();
  assert.equal(await page.getByRole("group", { name: "Active filters" }).count(), 0);
  await filters.click();
  assert.equal(await page.getByLabel("My color").inputValue(), "");
});

test("keyboard promotion keeps focus in the dialog and restores the board", async (t) => {
  const page = await pageWithAPI(t, (path, _request, reply) => {
    if (path === "/api/v1/games/browser-demo") return reply({ ...game, moves: [], initialFen: "7k/P7/8/8/8/8/8/4K3 w - - 0 1" });
    return reply(fixtures.failed.error, 404);
  });
  await page.goto(origin + "/games/browser-demo");
  const from = page.locator('[data-square="a7"]');
  await from.focus();
  for (const key of ["Enter", "ArrowUp", "Enter"]) await page.keyboard.press(key);
  await page.getByRole("dialog").waitFor();
  await fits(page, "promotion");
  await page.locator('dialog button[aria-label="queen"]:focus').waitFor();
  for (let i = 0; i < 7; i++) {
    await page.keyboard.press("Tab");
    assert.ok(await page.evaluate(() => document.querySelector("dialog").contains(document.activeElement)));
  }
  await page.keyboard.press("Escape");
  await page.getByRole("dialog").waitFor({ state: "hidden" });
  await page.locator('[data-square="a8"]:focus').waitFor();
});


test("library and replay with long names and the opening catalog fit across breakpoints", async (t) => {
  const longGame = { ...game, white: "LongName".repeat(12), black: "AnotherPlayer".repeat(6) };
  const page = await pageWithAPI(t, (path, _request, reply) => {
    if (path === "/api/v1/games") return reply({ ...fixtures.emptyGames, total: 1, items: [longGame] });
    if (path === "/api/v1/games/" + game.id) return reply(longGame);
    if (path.startsWith("/api/v1/practice/") || path === "/api/v1/exercises") return reply({ items: [] });
    return reply(fixtures.failed.error, 404);
  });
  for (const [path, ready, name] of [
    ["/games", ".game-row", "games"],
    ["/games/" + game.id, ".replay-controls", "replay"],
    ["/learning/openings", ".repertoire-row", "openings"],
  ]) {
    await page.goto(origin + path);
    await page.locator(ready).first().waitFor();
    for (const width of [320, 390, 680, 681, 768, 1024, 1440]) {
      await page.setViewportSize({ width, height: 850 });
      await fits(page, name + "-" + width);
    }
  }
});

test("Escape cancels a drag without moving the piece or blocking the next keyboard move", async (t) => {
  const page = await pageWithAPI(t, (path, _request, reply) => {
    if (path === "/api/v1/games/browser-demo") return reply(game);
    return reply(fixtures.failed.error, 404);
  });
  await page.goto(origin + "/games/browser-demo");
  const pawn = page.getByRole("button", { name: "e2, white pawn" });
  await pawn.focus();
  await pawn.hover();
  await page.mouse.down();
  await page.getByRole("button", { name: "e4, empty" }).hover();
  await page.locator('[data-square="e4"].drop-square').waitFor();
  await page.keyboard.press("Escape");
  await page.mouse.up();
  assert.equal(await page.locator(".drop-square, .piece-lifted, .selected-square").count(), 0);
  assert.equal(new URL(page.url()).searchParams.has("ply"), false);
  await pawn.press("Enter");
  for (const key of ["ArrowUp", "ArrowUp", "Enter"]) await page.keyboard.press(key);
  await page.getByRole("button", { name: "e4, white pawn" }).waitFor();
  assert.equal(new URL(page.url()).searchParams.get("ply"), "1");
});

test("board hints, right-click marks and arrows stay tied to the position", async (t) => {
  const fen = "4k3/8/8/3pP3/8/8/8/4K3 w - d6 0 2";
  const page = await pageWithAPI(t, (path, request, reply) => {
    if (path === "/api/v1/games/browser-demo") return reply({ ...game, initialFen: fen, moves: [] });
    if (path === "/api/v1/legal-moves") {
      assert.equal(new URL(request.url()).searchParams.get("fen"), fen);
      return reply(["e5e6", "e5d6"]);
    }
    return reply(fixtures.failed.error, 404);
  });
  await page.goto(origin + "/games/browser-demo");
  const square = (name) => page.locator(`[data-square="${name}"]`);
  const center = async (name) => {
    const box = await square(name).boundingBox();
    return [box.x + box.width / 2, box.y + box.height / 2];
  };
  await square("e5").click();
  await square("e6").locator(".legal-move").waitFor();
  await square("d6").locator(".legal-capture").waitFor();
  await square("e5").click();
  await page.mouse.move(...await center("e5"));
  await page.mouse.down();
  await page.mouse.move(...await center("e6"), { steps: 4 });
  await square("d6").locator(".legal-capture").waitFor();
  await page.mouse.move(...await center("e5"));
  await page.mouse.up();
  const arrow = async () => {
    await page.mouse.move(...await center("d6"));
    await page.mouse.down({ button: "right" });
    await page.mouse.move(...await center("a3"), { steps: 5 });
    await page.mouse.up({ button: "right" });
  };
  await square("e4").click({ button: "right" });
  await page.locator(".marked-square").waitFor();
  await square("e4").click({ button: "right" });
  assert.equal(await page.locator(".marked-square").count(), 0);
  await arrow();
  const path = page.locator(".board-marks path");
  await path.waitFor();
  await page.getByRole("button", { name: "Flip board" }).click();
  await arrow();
  assert.equal(await path.count(), 0);
  await arrow();
  await square("a3").click({ button: "right" });
  await square("e5").click();
  assert.equal(await page.locator(".marked-square, .board-marks").count(), 0);
  await square("e6").locator(".legal-move").waitFor();
});

test("every review verdict has distinct color, text and a board mark", async (t) => {
  const path = `/api/v1/games/${game.id}/review`;
  const { strengths, improvements } = fixtures.reviewSummary;
  const labels = ["Great", "Best", "Excellent", "Inaccuracy", "Mistake", "Blunder"];
  const items = labels.map((label, i) => ({ ...(i < 3 ? strengths[0] : improvements[0]), label, ply: i }));
  const page = await pageWithAPI(t, (route, _request, reply) => {
    if (route === path) return reply({ gameId: game.id, complete: true, moments: [] });
    if (route === path + "/summary") return reply({ ...fixtures.reviewSummary, gameId: game.id,
      strengths: items.slice(0, 3), improvements: items.slice(3) });
    return reply(fixtures.failed.error, 404);
  });
  await page.goto(origin + "/games/" + game.id + "/review");
  const colors = new Set();
  for (const label of labels) {
    await page.locator(`.review-decision[data-verdict="${label}"]`).focus();
    const mark = page.locator(`.position-preview .board .move-mark[data-verdict="${label}"]`);
    await mark.waitFor();
    assert.equal(await page.locator(".position-preview .move-verdict").evaluate((el) => el.lastChild.textContent), label);
    colors.add(await mark.evaluate((el) => getComputedStyle(el).backgroundColor));
  }
  assert.equal(colors.size, labels.length);
  await fits(page, "review-verdicts");
});

test("laptop review previews the resulting position by pointer and keyboard", async (t) => {
  const path = `/api/v1/games/${game.id}/review`;
  const page = await pageWithAPI(t, (route, _request, reply) => {
    if (route === path) return reply({ gameId: game.id, complete: true, moments: [] });
    if (route === path + "/summary") return reply({ ...fixtures.reviewSummary, gameId: game.id });
    return reply(fixtures.failed.error, 404);
  });
  await page.goto(origin + "/games/" + game.id + "/review");
  const preview = page.getByRole("figure", { name: "Position after the selected move" });
  const piece = (square) => preview.locator(`[data-square="${square}"] .piece`);
  await piece("d1").waitFor();
  const mark = preview.locator(".board .move-mark");
  assert.equal(await mark.innerText(), "??");
  const badColor = await mark.evaluate((el) => getComputedStyle(el).backgroundColor);
  assert.equal(await piece("e1").count(), 0);
  await page.getByRole("button", { name: "2. Kf1 · Great" }).hover();
  await piece("f1").waitFor();
  assert.equal(await mark.innerText(), "!");
  assert.notEqual(await mark.evaluate((el) => getComputedStyle(el).backgroundColor), badColor);
  await page.getByRole("button", { name: "1. Rd1 · Blunder" }).focus();
  await piece("g1").waitFor();
  for (const [width, height] of [[1280, 720], [1366, 768], [1440, 900]]) {
    await page.setViewportSize({ width, height });
    await fits(page, "review-laptop-" + width);
    const board = await preview.boundingBox();
    const moves = await page.locator(".review-decision").first().boundingBox();
    assert.ok(board.width >= 450 && board.y + board.height <= height);
    assert.ok(board.x + board.width < moves.x);
  }
});

test("blind review unlocks a replayable summary only after finishing", async (t) => {
  const path = `/api/v1/games/${game.id}/review`;
  const moments = [{ id: "p1", promptId: "p1", ply: 0, addressed: true, attemptId: null,
    skipReason: "known", exerciseId: null, theme: null, useful: null }];
  const initialFen = fixtures.reviewSummary.improvements[0].fen;
  const line = ["e1d1", "g7g6", "g1f1", "h7h5"];
  const positions = variationPositions(initialFen, line);
  const moves = line.map((uci, i) => ({ ply: i + 1, uci, san: ["Rd1", "g6", "Kf1", "h5"][i], fen: positions[i + 1] }));
  const points = [null, -90, 0, 35, 120].map((centipawns, ply) =>
    ({ ply, centipawns, mate: ply === 0 ? 1 : null, expectedScore: null }));
  let complete = false, summaries = 0, writes = 0;
  const page = await pageWithAPI(t, (route, request, reply) => {
    if (request.method() !== "GET") writes++;
    if (route === path) return reply({ gameId: game.id, complete, moments });
    if (route === "/api/v1/games/" + game.id || route === "/api/v1/games/" + game.id + "/analysis") {
      assert.ok(complete);
      return reply(route.endsWith("/analysis") ? { points } : { ...game, initialFen, moves });
    }
    if (route === "/api/v1/legal-moves") return reply(["e1e8", "e1d1", "e1e2"]);
    if (route === "/api/v1/prompts/p1") return reply(fixtures.blind);
    if (route === path + "/complete") {
      assert.equal(request.method(), "POST");
      complete = true;
      return reply({ gameId: game.id, complete, moments });
    }
    if (route === path + "/summary") {
      summaries++;
      return reply({ ...fixtures.reviewSummary, gameId: game.id });
    }
    return reply(fixtures.failed.error, 404);
  });
  const button = (name) => page.getByRole("button", { name, exact: true });
  await page.goto(`${origin}/games/${game.id}/review?view=positions&ply=1`);
  await button("Reveal answer").waitFor();
  assert.equal(summaries, 0);
  assert.equal(await page.getByText(/Great|Blunder|Re8#|Moves within tolerance/).count(), 0);
  await button("Finish review").click();
  await page.getByRole("heading", { name: "What went well" }).waitFor();
  await page.getByRole("heading", { name: "What to improve" }).waitFor();
  await page.getByText(/1 of 2 decisions/).waitFor();
  await fits(page, "balanced-summary");
  const bar = page.locator(".evaluation-bar");
  const back = page.getByRole("button", { name: /Back to summary/ });
  await button("Review full game").click();
  await bar.getByText("+M1").waitFor();
  const previousMove = button("Previous move");
  assert.equal(await previousMove.getAttribute("aria-disabled"), "true");
  assert.equal(await previousMove.evaluate((button) => button.disabled), false);
  await button("Next move").click();
  await page.getByRole("heading", { name: "1. Rd1" }).waitFor();
  await button("Next key moment").click();
  await page.getByText("Key moment 2 of 2").waitFor();
  await page.locator('.guide-board [data-square="f1"] .move-mark[data-verdict="Great"]').waitFor();
  await page.locator('.guide-notation [aria-current][data-verdict="Great"]').waitFor();
  await page.keyboard.press("ArrowLeft");
  await page.getByRole("heading", { name: "1... g6" }).waitFor();
  assert.equal(await page.locator(".guide-board .move-mark").count(), 0);
  await page.keyboard.press("Shift+ArrowRight");
  await bar.getByText("+0.35").waitFor();
  await page.locator(".score-canvas").click();
  assert.equal(await page.locator(".guide-notation [aria-current]").innerText(), "g6");
  await button("h5").click();
  await bar.getByText("+1.20").waitFor();
  await button("Flip board").click();
  await button("Previous key moment").click();
  await page.getByRole("img", { name: "Chessboard, black at bottom" }).waitFor();
  await page.locator('.guide-board [data-square="f1"] .move-mark').waitFor();
  await fits(page, "guided-review");
  const theme = page.getByRole("combobox", { name: "Theme", exact: true });
  const boardColor = () => page.locator(".square-dark:not(.last-move)").first()
    .evaluate((el) => getComputedStyle(el).backgroundColor);
  const original = await boardColor();
  for (const mode of ["light", "dark"]) {
    await theme.selectOption(mode);
    assert.equal(await boardColor(), original);
    assert.equal(await page.locator(".guide-notation [aria-current]").getAttribute("data-verdict"), "Great");
    assert.equal(await bar.getAttribute("data-orientation"), "black");
    await bar.getByText("+0.35").waitFor();
  }
  await theme.selectOption("system");
  await back.click();
  await button("First key moment").click();
  await bar.getByText("-0.90").waitFor();
  await button("Retry position").click();
  assert.equal(await bar.count(), 0);
  await button("Hint").click();
  await page.getByText("Look for a move with your rook.").waitFor();
  await button("Another hint").click();
  await page.getByText("Start from e1.").waitFor();
  await button("e1, white rook").click();
  await button("d2, empty").click();
  await page.getByText("That move isn’t legal. Try again.").waitFor();
  await button("e1, white rook").click();
  await button("e8, empty").click();
  await page.getByText("You found the recommended move.").waitFor();
  await button("Try again").click();
  await button("Reveal move").click();
  await page.getByText("Stockfish recommends", { exact: true }).waitFor();
  await button("Return to game").click();
  assert.equal(writes, 1);
  await bar.getByText("-0.90").waitFor();
  await back.click();
  await button("2. Kf1 · Great").click();
  await button("Compare lines").click();
  const replay = page.getByRole("region", { name: "Decision replay" });
  await replay.getByText("Before your move").waitFor();
  const arrows = replay.getByRole("checkbox", { name: "Show next move" });
  const target = replay.locator(".guide-target");
  await replay.getByText("Your move · White Kf1").waitFor();
  assert.equal(await target.getAttribute("data-square"), "f1");
  assert.equal(await replay.locator(".board-marks path").count(), 1);
  await arrows.uncheck();
  assert.equal(await replay.locator(".guide-target, .board-marks").count(), 0);
  await page.keyboard.press("ArrowRight");
  await replay.getByText("Kf1 · 1 of 2").waitFor();
  assert.equal(await target.count(), 0);
  await arrows.check();
  await replay.getByText("Opponent reply · Black h5").waitFor();
  assert.equal(await target.getAttribute("data-square"), "h5");
  await button("Alternative").click();
  await replay.getByText("Compare your move with this weaker alternative.").waitFor();
  await replay.getByText("Weaker alternative · White Kh1").waitFor();
  assert.equal(await target.getAttribute("data-square"), "h1");
  await replay.getByText("Before your move").waitFor();
  await button("Next move").click();
  await replay.getByText("Kh1 · 1 of 2").waitFor();
  await page.keyboard.press("Escape");
  await back.waitFor();
  await page.keyboard.press("Escape");
  await button("2. Kf1 · Great").waitFor();
  assert.ok(await button("2. Kf1 · Great").evaluate((el) => el === document.activeElement));
  await page.setViewportSize({ width: 360, height: 780 });
  await fits(page, "balanced-mobile");
  await button("1. Rd1 · Blunder").click();
  await bar.getByText("-0.90").waitFor();
  await fits(page, "guided-mobile");
  await button("Compare lines").click();
  await button("Alternative").click();
  await replay.getByText("Stockfish recommends this stronger continuation.").waitFor();
  await replay.getByText("Recommended move · White Re8#").waitFor();
  assert.equal(await target.getAttribute("data-square"), "e8");
  await page.keyboard.press("End");
  await replay.getByText("Re8# · 1 of 1").waitFor();
  await replay.getByText("End of line").waitFor();
  assert.equal(await replay.locator(".guide-target, .board-marks").count(), 0);
  await fits(page, "balanced-replay");
  await page.reload();
  await bar.getByText("-0.90").waitFor();
  await back.click();
  await button("Review positions").click();
  await button("Show summary").click();
  await button("2. Kf1 · Great").waitFor();
});

test("a quiet review retries summary loading and offers reanalysis for older games", async (t) => {
  const path = `/api/v1/games/${game.id}/review`;
  let count = 0;
  const page = await pageWithAPI(t, (route, _request, reply) => {
    if (route === "/api/v1/games/" + game.id) return reply({ ...game, initialFen: game.moves[0].fen,
      moves: [{ ...game.moves[1], ply: 1 }], playerColor: "black" });
    if (route === "/api/v1/games/" + game.id + "/analysis") return reply({ points: [] });
    if (route === path) return reply({ gameId: game.id, complete: false, moments: [] });
    if (route === path + "/summary") {
      if (++count === 1) return reply(fixtures.failed.error, 503);
      return reply({ gameId: game.id, legacy: count > 2, accuracy: { within: 0, total: 0 }, strengths: [], improvements: [] });
    }
    return reply(fixtures.failed.error, 404);
  });
  await page.goto(`${origin}/games/${game.id}/review`);
  await page.getByRole("button", { name: "Try again" }).click();
  await page.getByText("Unavailable", { exact: true }).waitFor();
  assert.equal(await page.getByText("0 highlights").count(), 2);
  await page.getByRole("button", { name: "Review full game" }).click();
  await page.getByRole("button", { name: "Next move" }).click();
  await page.getByRole("heading", { name: "1... e5" }).waitFor();
  assert.equal(await page.getByRole("button", { name: /key moment/ }).count(), 0);
  await page.getByRole("button", { name: /Back to summary/ }).click();
  await page.reload();
  const reanalyze = page.getByRole("button", { name: "Reanalyze game" });
  await reanalyze.waitFor();
  const warning = page.locator("#reanalysis-effects");
  assert.ok(await warning.isVisible());
  assert.equal(await reanalyze.getAttribute("aria-describedby"), "reanalysis-effects");
  assert.match(await warning.innerText(), /completion and confirmed themes.*stop counting.*Rapid progress and your weakness profile/);
  assert.match(await warning.innerText(), /Saved exercises, due dates and practice history stay the same/);
  assert.equal(await page.getByText("Moves within tolerance").count(), 0);
});

test("replay evaluation follows the position and board orientation only when enabled", async (t) => {
  const path = "/api/v1/games/" + game.id;
  let reads = 0;
  const page = await pageWithAPI(t, (route, _request, reply) => {
    if (route === path) return reply({ ...game, reviewStatus: "complete" });
    if (route === path + "/analysis") {
      reads++;
      return reply({ points: [0, 125, -125].map((centipawns, ply) => ({ ply, centipawns, mate: null, expectedScore: null })) });
    }
    return reply(fixtures.failed.error, 404);
  });
  await page.goto(origin + "/games/" + game.id);
  const button = (name) => page.getByRole("button", { name, exact: true });
  await button("Show evaluation").waitFor();
  assert.equal(reads, 0);
  await button("Show evaluation").click();
  const bar = page.locator(".evaluation-bar");
  await bar.getByText("0.00").waitFor();
  await page.locator(".score-chart select").selectOption("1");
  await bar.getByText("+1.25").waitFor();
  await button("Flip board").click();
  assert.equal(await bar.getAttribute("data-orientation"), "black");
  await button("Final position").click();
  await bar.getByText("-1.25").waitFor();
  assert.equal(await bar.getAttribute("data-side"), "black");
  await fits(page, "replay-evaluation");
  await button("Hide evaluation").click();
  assert.equal(await bar.count(), 0);
});

test("explore a review decision, follow a reply and replace a move without grading", async (t) => {
  const path = "/api/v1/games/" + game.id;
  const initialFen = fixtures.reviewSummary.improvements[0].fen;
  const [, afterRook, afterReply] = variationPositions(initialFen, ["e1d1", "g7g6"]);
  const moves = [{ ply: 1, uci: "e1d1", san: "Rd1", fen: afterRook }];
  const searches = [], writes = [];
  const page = await pageWithAPI(t, (route, request, reply) => {
    if (route === "/api/v1/review/explore") {
      const input = request.postDataJSON();
      searches.push(input);
      if (input.move === "e1d1") return reply({ fen: afterRook, san: "Rd1", score: .35,
        best: "e1e8", bestSAN: "Re8#", bestScore: 1, reply: "g7g6", replySAN: "g6" });
      if (input.move === "g7g6") return reply({ fen: afterReply, san: "g6", score: .65,
        best: "g7g6", bestSAN: "g6", bestScore: .65 });
      if (input.move === "e1e8") return reply({ fen: variationPositions(initialFen, ["e1e8"])[1],
        san: "Re8#", score: 1, best: "e1e8", bestSAN: "Re8#", bestScore: 1, outcome: "1-0" });
      return reply({ message: "Engine unavailable", retryable: true }, 503);
    }
    if (request.method() !== "GET") writes.push(route);
    if (route === path) return reply({ ...game, initialFen, moves });
    if (route === path + "/review") return reply({ gameId: game.id, complete: true, moments: [] });
    if (route === path + "/review/summary") return reply({ ...fixtures.reviewSummary, gameId: game.id, strengths: [] });
    if (route === path + "/analysis") return reply({ points: [] });
    if (route === "/api/v1/legal-moves") return reply(["e1d1", "e1e8", "e1e2"]);
    return reply(fixtures.failed.error, 404);
  });
  const button = (name) => page.getByRole("button", { name, exact: true });
  await page.goto(origin + "/games/" + game.id + "/review?view=game&ply=1");
  await button("Flip board").click();
  await button("Explore position").click();
  await button("e1, white rook").click();
  await button("e2, empty").click();
  await page.getByRole("alert").getByText("Engine unavailable").waitFor();
  await button("e1, white rook").click();
  await button("d1, empty").click();
  await page.getByText("35%", { exact: true }).waitFor();
  await fits(page, "explore-line");
  await button("Play reply g6").click();
  await page.getByText("Expected score for Black").waitFor();
  await button("Undo move").click();
  await page.setViewportSize({ width: 360, height: 780 });
  await fits(page, "explore-mobile");
  await button("Try Re8# instead").click();
  await page.getByText("End of line · 1-0").waitFor();
  await button("Reset position").click();
  await button("e1, white rook").waitFor();
  await page.getByRole("button", { name: /Return to game/ }).click();
  await page.getByRole("heading", { name: "1. Rd1" }).waitFor();
  await page.getByRole("img", { name: "Chessboard, black at bottom" }).waitFor();
  assert.deepEqual(searches, [{ fen: initialFen, move: "e1e2" }, { fen: initialFen, move: "e1d1" },
    { fen: afterRook, move: "g7g6" }, { fen: initialFen, move: "e1e8" }]);
  assert.deepEqual(writes, []);
});

test("Home prioritizes import, due exercises, daily practice and unfinished reviews", async (t) => {
  let empty = true, due = true;
  const page = await pageWithAPI(t, (path, request, reply) => {
    if (path === "/api/v1/games") {
      const filtered = new URL(request.url()).searchParams.get("reviewStatus");
      return reply(empty ? fixtures.emptyGames : { total: 1, items: [{ ...game, reviewStatus: filtered || "in_progress" }] });
    }
    if (path === "/api/v1/practice/due") return reply({ items: due ? [{}] : [] });
    if (path === "/api/v1/practice/set") return reply({ items: [{}], daily: { completed: 1, items: [{}] },
      profile: { games: 8, rows: [{ theme: "Knight fork", games: 3, examples: [{ gameId: "abc", ply: 5, severity: "Blunder" }] }] } });
    return reply(fixtures.failed.error, 404);
  });
  await page.goto(origin);
  await page.getByRole("link", { name: "Import a game" }).click();
  await page.getByText("No saved games").waitFor();
  empty = false;
  await page.getByRole("link", { name: "Home" }).click();
  await page.getByText("1 exercise due").waitFor();
  assert.equal(await page.getByText("Resume").locator("..").getAttribute("href"), "/games/browser-demo/review");
  assert.equal(await page.getByText("Blunder · Move 3").getAttribute("href"), "/games/abc?ply=5");
  await fits(page, "home");
  await page.setViewportSize({ width: 320, height: 720 });
  await fits(page, "home-small");
  assert.equal(await page.locator(".site-header nav a").evaluateAll(links => new Set(links.map(link => link.offsetTop)).size), 1);
  due = false;
  await page.reload();
  await page.getByText("1 of 2 positions complete").waitFor();
  await page.getByText("Open daily plan").click();
  await page.getByRole("heading", { name: "Today’s plan" }).waitFor();
});

test("Rapid pilot keeps the selected baseline through reloads and separates incomplete reviews", async (t) => {
  const baseline = { gameIds: Array.from({ length: 10 }, (_, i) => "game-" + i), gameCount: 10, reviewedCount: 10,
    missingRatingCount: 0, themes: [{ theme: "Fork", gameCount: 2, gameIds: ["game-1", "game-2"] }, { theme: "Pin", gameCount: 1, gameIds: ["game-1"] }] };
  let missing = false, finished = false;
  const page = await pageWithAPI(t, (path, request, reply) => {
    if (path === "/api/v1/practice/set") return reply({ profile: null });
    if (path === "/api/v1/progress/rapid") {
      const anchor = new URL(request.url()).searchParams.get("baselineEnd");
      const followUp = finished ? { ...baseline, themes: [] } : { gameIds: ["new"], gameCount: 1, reviewedCount: 0, missingRatingCount: 0, themes: [] };
      return reply({ recent: baseline, previous: followUp, ratings: [], firstTry: { total: 0, correct: 0 },
        pilot: !missing && anchor === "game-0" ? { baseline, followUp } : undefined });
    }
    return reply(fixtures.failed.error, 404);
  });
  await page.goto(origin + "/progress");
  await page.getByRole("button", { name: "Fork · 2 of 10" }).waitFor();
  assert.equal(await page.getByRole("button", { name: /Pin/ }).count(), 0);
  await page.getByRole("button", { name: "Fork · 2 of 10" }).click();
  await page.getByText("Awaiting reviews").waitFor();
  await page.reload();
  await page.getByText("Confirmed in 2 of 10 reviewed games").waitFor();
  await fits(page, "pilot");
  await page.setViewportSize({ width: 320, height: 730 });
  await fits(page, "pilot-small");
  finished = true;
  await page.reload();
  await page.getByText(/2 fewer games/).waitFor();
  missing = true;
  await page.reload();
  await page.getByText(/no longer matches/).waitFor();
  await page.getByText("Reset pilot").click();
  await page.getByRole("button", { name: "Clear focus and baseline" }).click();
  await page.getByRole("button", { name: "Fork · 2 of 10" }).waitFor();
});
