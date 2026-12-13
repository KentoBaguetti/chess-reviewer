import { moveGroups } from "./chess.ts";
import type { Game, PlayGame } from "./models";

export function continuationPGN(game: PlayGame, source?: Game) {
  if (game.result === "*" || !game.line.length) throw new Error("Finish a game with moves before saving.");
  const fen = game.openingFen || (source && source.id === game.gameId &&
    (game.startPly === 0 ? source.initialFen : source.moves[game.startPly - 1]?.fen));
  if (!fen) throw new Error("The starting position is unavailable.");

  // PGN deduplication includes player names but ignores Event and custom tags.
  // Reopening a play session must match it, even when another game followed the same line.
  const engine = `Stockfish (${encodeURIComponent(game.id)})`;
  const white = game.playerColor === "white";
  const moves = moveGroups(game.line, fen).map(({ number, white, black }) =>
    white ? `${number}. ${white.san}${black ? " " + black.san : ""}` : `${number}... ${black!.san}`);
  return [
    '[Event "Chess Lab continuation"]',
    `[White "${white ? "You" : engine}"]`,
    `[Black "${white ? engine : "You"}"]`,
    `[WhiteElo "${white ? game.playerRating : game.engineRating}"]`,
    `[BlackElo "${white ? game.engineRating : game.playerRating}"]`,
    `[Result "${game.result}"]`,
    '[SetUp "1"]',
    `[FEN "${fen}"]`,
    "",
    [...moves, game.result].join(" "),
  ].join("\n");
}
