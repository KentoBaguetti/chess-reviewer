import { boardFromFen, initialFen, variationPositions } from "./chess.ts";
import type { OpeningGame, OpeningProgress } from "./models";
import { openings, type Opening, type OpeningLine } from "./openings.ts";

// Move clocks do not affect the next book move. A double pawn advance
// matters only when an adjacent pawn could capture en passant.
export function positionKey(fen: string) {
  const [board, side, rights, target] = fen.split(" ");
  const base = [board, side, rights].join(" ");
  if (!target || target === "-") return base;
  const pieces = boardFromFen(fen);
  for (const offset of [-1, 1]) {
    const square = String.fromCharCode(target.charCodeAt(0) + offset) + (side === "w" ? "5" : "4");
    const pawn = pieces.get(square);
    if (pawn?.type === "p" && pawn.color[0] === side) return base + " " + target;
  }
  return base;
}

export interface Branch {
  opening: Opening;
  line: OpeningLine;
  positions: string[];
  ply: number;
  key: string;
  move: string;
  san: string;
  hint: string;
  player: boolean;
}
export function buildBook(opening: Opening) {
  const nodes = new Map<string, Branch[]>();
  const routes = opening.lines.map((line) => {
    const positions = variationPositions(initialFen, line.moves.map(([uci]) => uci));
    const steps = line.moves.map(([move, san], ply) => {
      const key = opening.id + "/" + positionKey(positions[ply]);
      const player = ply % 2 === (opening.color === "white" ? 0 : 1);
      const branch = { opening, line, positions, ply, key, move, san, player,
        hint: player ? line.hints[Math.floor(ply / 2)] : "" };
      const options = nodes.get(key) ?? [];
      options.push(branch);
      nodes.set(key, options);
      return branch;
    });
    return { line, positions, steps };
  });
  return { opening, nodes, routes };
}
export type Book = ReturnType<typeof buildBook>;
export type Route = Book["routes"][number];
export const books = openings.map(buildBook);
export const lineKey = (opening: Opening, line: OpeningLine) => opening.id + ":" + line.id;
export function active(branch: Branch, profile: OpeningProgress) {
  return profile.choices[lineKey(branch.opening, branch.line)] !== "off";
}
export function options(book: Book, fen: string, profile: OpeningProgress) {
  return (book.nodes.get(book.opening.id + "/" + positionKey(fen)) ?? []).filter((b) => active(b, profile));
}
export function uniqueMoves(branches: Branch[]) {
  const seen = new Set<string>();
  return branches.filter(({ move }) => !seen.has(move) && seen.add(move));
}
export function cardsFor(book: Book, profile: OpeningProgress) {
  return [...book.nodes.values()].flatMap((branches) => {
    const step = branches.find((b) => b.player && active(b, profile));
    return step ? [step] : [];
  });
}
export function mastery(steps: Branch[], progress: OpeningProgress) {
  const sum = steps.reduce((total, step) => {
    const card = progress.cards[step.key];
    if (!card) return total;
    return total + Math.min(4, card.streak) * (card.due < progress.today ? .5 : 1);
  }, 0);
  return steps.length ? Math.round(100 * sum / (steps.length * 4)) : 0;
}

export interface Repair {
  game: OpeningGame;
  step: Branch;
  ply: number;
  loss: number | null;
}
export interface Match {
  game: OpeningGame;
  book: Book;
  depth: number;
  score: number | null;
  repair?: Repair;
  opponentMove?: string;
}

// Assign one opening per game. A shared 1.d4 or 1.e4 alone is not
// evidence for either repertoire. A later position can transpose back in.
export function matchGame(game: OpeningGame, profile: OpeningProgress): Match | undefined {
  let best: Match | undefined;
  for (const book of books) {
    if (book.opening.color !== game.playerColor || profile.choices[book.opening.id] === "off") continue;
    let depth = 0;
    let repair: Repair | undefined;
    let opponentMove: string | undefined;
    for (let i = 0; i < game.moves.length; i++) {
      const move = game.moves[i];
      const before = game.moves[i - 1];
      const branches = options(book, before?.fen ?? initialFen, profile);
      if (branches.some((b) => b.move === move.uci)) {
        depth = i + 1;
        continue;
      }
      if (!branches.length || !depth) continue;
      // A move reaching the same known position by another order is in book.
      if (options(book, move.fen, profile).length) continue;
      if (!branches[0].player) {
        opponentMove ??= move.uci;
      } else if (!repair) {
        const loss = before?.expectedScore == null || move.expectedScore == null ? null :
          Math.max(0, before.expectedScore - move.expectedScore);
        repair = { step: branches[0], game, ply: i, loss };
      }
    }
    const minimum = game.playerColor === "white" ? 3 : 2;
    if (depth >= minimum && (!best || best.depth < depth)) {
      best = { book, game, depth, score: game.moves[depth - 1].expectedScore, repair, opponentMove };
    }
  }
  return best;
}

export function repairsFor(matches: Match[]) {
  const groups = new Map<string, Repair[]>();
  for (const { repair } of matches) {
    if (!repair) continue;
    const group = groups.get(repair.step.key) ?? [];
    group.push(repair);
    groups.set(repair.step.key, group);
  }
  const weight = (group: Repair[]) => group.reduce((n, r) => n + 1 + (r.loss ?? 0) * 5, 0);
  return [...groups.values()].sort((a, b) => weight(b) - weight(a));
}

export const dailyLimit = 12;
export function dailyPlan(progress: OpeningProgress, repairs: Repair[][]) {
  const cards = books.filter(({ opening }) => progress.choices[opening.id] !== "off")
    .flatMap((book) => cardsFor(book, progress));
  const record = (step: Branch) => progress.cards[step.key];
  const completed = cards.filter((step) => record(step)?.last === progress.today && record(step).due > progress.today).length;
  const priority = new Map(repairs.map(([item], index) => [item.step.key, index]));
  const rank = (b: Branch) => priority.get(b.key) ?? 999;
  const secondary = (b: Branch) => Number(progress.choices[b.opening.id] === "secondary");
  const items = cards.filter((b) => !record(b) || record(b).due <= progress.today)
    .sort((a,b) => (record(a)?.due ?? "9999").localeCompare(record(b)?.due ?? "9999") ||
      rank(a) - rank(b) || secondary(a) - secondary(b) || a.ply - b.ply);
  return { completed, items: items.slice(0, Math.max(0, dailyLimit - completed)) };
}

export function randomReply(branches: Branch[], profile: OpeningProgress, random = Math.random) {
  // Repeated replies across reference lines get more weight. Favor weak continuations.
  const weights = branches.map((b) => {
    const next = b.opening.id + "/" + positionKey(b.positions[b.ply + 1]);
    return 5 - Math.min(4, profile.cards[next]?.streak ?? 0);
  });
  let sample = random() * weights.reduce((a,b) => a + b, 0);
  return branches.find((_, i) => (sample -= weights[i]) < 0) ?? branches[0];
}
