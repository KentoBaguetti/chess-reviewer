import test from "node:test";
import assert from "node:assert/strict";
import { books, cardsFor, dailyPlan, lineKey, mastery, matchGame, options, positionKey, randomReply, repairsFor, uniqueMoves } from "../src/repertoire.ts";
import { initialFen, variationPositions } from "../src/chess.ts";

const empty = { today: "2026-12-11", choices: {}, cards: {} };
const [london, queen, caro, sicilian] = books;

function game(playerColor, moves) {
  const positions = variationPositions(initialFen, moves);
  return { id: "demo", playerColor, moves: moves.map((uci, i) => ({ uci, fen: positions[i+1], expectedScore: null })) };
}

test("book nodes merge move orders and distinguish castling and en passant availability", () => {
  const viaBishop = london.routes[0].positions.at(-1);
  const viaKnight = london.routes.find((r) => r.line.id === "knight-first").positions[11];
  assert.equal(positionKey(viaBishop), positionKey(viaKnight));
  assert.equal(options(london, viaBishop, empty)[0].san, "Bd6");
  assert.notEqual(positionKey(viaBishop), positionKey(viaKnight.replace("KQkq", "kq")));
  const ep = "4k3/8/8/3pP3/8/8/8/4K3 w - d6 0 2";
  assert.notEqual(positionKey(ep),positionKey(ep.replace("d6","-")));
  assert.equal(positionKey(initialFen), positionKey(initialFen.replace("0 1", "8 5")));
});

test("random replies follow enabled branches and player alternatives share a decision", () => {
  const afterC4 = queen.routes[0].positions[3];
  const choices = options(queen, afterC4, empty);
  assert.ok(uniqueMoves(choices).length >= 5);
  assert.equal(randomReply(choices,empty,()=>0).san,"dxc4");
  const disabled = { ...empty, choices: { [lineKey(queen.opening,queen.routes[0].line)]: "off" } };
  assert.ok(!options(queen,afterC4,disabled).some((b)=>b.san==="dxc4"));
  assert.deepEqual(uniqueMoves(options(london,london.routes[0].positions[2],empty)).map(b=>b.san),["Bf4","Nf3"]);
});

test("daily cards prioritize due reviews and game departures while respecting pauses", () => {
  const step = cardsFor(caro,empty).at(-1);
  const repair = cardsFor(sicilian,empty).at(-1);
  const profile = { ...empty, choices: { london:"off" }, cards: {
    [step.key]: { streak: 2, due: "2026-12-10", last: "2026-12-03" },
  } };
  const plan = dailyPlan(profile,[[{step:repair}]]);
  assert.equal(plan.items.length, 12);
  assert.equal(plan.items[0]?.key, step.key);
  assert.equal(plan.items[1]?.key, repair.key);
  assert.equal(new Set(plan.items.map(b=>b.key)).size,12);
  assert.ok(!plan.items.some(b=>b.opening.id==="london" || !b.player));
  assert.equal(mastery([step],profile),25);
  profile.cards[step.key] = {streak:3, last:profile.today, due:"2026-12-25"};
  assert.equal(mastery([step],profile),75);
  assert.equal(dailyPlan(profile,[]).items.length,11);
});

test("real game repair uses the first player departure and preserves a missing score", () => {
  const moves = ["e2e4","c7c6","d2d4","d7d5","e4e5","a7a6"];
  const real = game("black",moves);
  const match = matchGame(real,empty);
  assert.equal(match?.book.opening.id,caro.opening.id);
  assert.equal(match.repair.ply,5);
  assert.equal(match.repair.loss,null);
  assert.equal(match.repair.step.positions[match.repair.step.ply],real.moves[4].fen);
  real.moves[4].expectedScore=.5;
  real.moves[5].expectedScore=.25;
  const second = matchGame(real,empty);
  assert.equal(second.repair.loss,.25);
  assert.equal(repairsFor([match,second])[0].length,2);
  assert.equal(matchGame(real,{ ...empty, choices: {"caro-kann":"off"} } )?.book.opening.id,undefined);
  assert.equal(matchGame(game("white",["d2d4","d7d5"]),empty )?.book.opening.id,undefined);
  const white = matchGame(game("white",["d2d4","d7d5","c2c4","e7e6","b1c3","a7a5"]),empty);
  assert.equal(white?.book.opening.id,queen.opening.id);
  assert.equal(white.repair,undefined);
  assert.equal(white.opponentMove,"a7a5");
});
