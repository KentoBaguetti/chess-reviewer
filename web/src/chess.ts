import type { Color } from "./models";

export const initialFen = "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1";
export const files = "abcdefgh";
export const pieceNames = { k: "king", q: "queen", r: "rook", b: "bishop", n: "knight", p: "pawn" } as const;
export type PieceType = keyof typeof pieceNames;
export type Square = string;

export interface Piece {
  color: Color;
  type: PieceType;
}

export function boardFromFen(fen: string): Map<Square, Piece> {
  const board = new Map<Square, Piece>();
  const ranks = fen.split(" ")[0]?.split("/") ?? [];
  for (const [row, rank] of ranks.entries()) {
    let column = 0;
    for (const token of rank) {
      if (token >= "1" && token <= "8") {
        column += Number(token);
      } else {
        const type = token.toLowerCase() as PieceType;
        if (type in pieceNames && column < 8 && row < 8) {
          board.set(`${files[column]}${8 - row}`, { color: type === token ? "black" : "white", type });
        }
        column++;
      }
    }
  }
  return board;
}

export function boardSquares(orientation: Color): Square[] {
  const squares = Array.from({ length: 64 }, (_, index) => `${files[index % 8]}${8 - Math.floor(index / 8)}`);
  return orientation === "black" ? squares.reverse() : squares;
}

export function opposite(color: Color): Color {
  return color === "white" ? "black" : "white";
}

export function isDark(square: Square): boolean {
  return (files.indexOf(square[0]) + Number(square[1])) % 2 === 1;
}

export function isPromotion(piece: Piece | undefined, destination: Square): boolean {
  return piece?.type === "p" && destination[1] === (piece.color === "white" ? "8" : "1");
}

export function pieceShifts(uci: string, startingPosition: ReadonlyMap<Square, Piece>, reverse: boolean) {
  const from = uci.slice(0, 2);
  const to = uci.slice(2, 4);
  const shifts = [{ from, to }];
  if (startingPosition.get(from)?.type === "k" && from === "e" + to[1]) {
    if (to[0] === "g") shifts.push({ from: "h" + to[1], to: "f" + to[1] });
    if (to[0] === "c") shifts.push({ from: "a" + to[1], to: "d" + to[1] });
  }
  return reverse ? shifts.map(({ from, to }) => ({ from: to, to: from })) : shifts;
}

export function variationPositions(fen: string, moves: string[]): string[] {
  const positions = [fen];
  const board = boardFromFen(fen);
  const [, side, castling, , halfmove, fullmove] = fen.split(" ");
  let turn = side === "b" ? "black" : "white";
  const rights = new Set(castling === "-" ? "" : castling);
  const rookRights: Record<string, string> = { a1: "Q", h1: "K", a8: "q", h8: "k" };
  let half = Number(halfmove);
  let full = Number(fullmove);
  for (const uci of moves) {
    const from = uci.slice(0, 2);
    const to = uci.slice(2, 4);
    const promoted = uci.at(4) as PieceType | undefined;
    const piece = board.get(from);
    if (!piece || piece.color !== turn || !/^[a-h][1-8][a-h][1-8][qrbn]?$/.test(uci)) break;

    if (piece.type === "p" && from[0] !== to[0] && !board.has(to)) {
      board.delete(to[0] + from[1]); // En passant.
    }
    if (piece.type === "k" && from[0] === "e" && from[1] === to[1] && (to[0] === "c" || to[0] === "g")) {
      const rookFrom = (to[0] === "c" ? "a" : "h") + from[1];
      const rookTo = (to[0] === "c" ? "d" : "f") + from[1];
      const rook = board.get(rookFrom);
      if (rook?.type !== "r" || rook.color !== turn) break;
      board.delete(rookFrom);
      board.set(rookTo, rook);
    }
    if (piece.type === "k") {
      for (const right of turn === "white" ? "KQ" : "kq") rights.delete(right);
    }
    rights.delete(rookRights[from]);
    rights.delete(rookRights[to]);
    const target = piece.type === "p" && Math.abs(Number(to[1]) - Number(from[1])) === 2
      ? from[0] + (turn === "white" ? "3" : "6") : "-";
    half = piece.type === "p" || board.has(to) ? 0 : half + 1;
    if (turn === "black") full++;
    board.delete(from);
    board.set(to, { color: piece.color, type: promoted ?? piece.type });
    turn = opposite(turn);
    positions.push([placement(board), turn[0], [...rights].join("") || "-", target, half, full].join(" "));
  }
  return positions;
}

function placement(board: Map<Square, Piece>): string {
  const ranks: string[] = [];
  for (let rank = 8; rank >= 1; rank--) {
    let row = "";
    let empty = 0;
    for (const file of files) {
      const piece = board.get(file + rank);
      if (!piece) {
        empty++;
      } else {
        if (empty > 0) row += empty;
        row += piece.color === "white" ? piece.type.toUpperCase() : piece.type;
        empty = 0;
      }
    }
    ranks.push(row + (empty || ""));
  }
  return ranks.join("/");
}

export function moveGroups<T>(moves: T[], fen: string) {
  const fields = fen.split(" ");
  const result: { number: number; white?: T; black?: T }[] = [];
  const initialHalfMove = fields[1] === "b" ? 1 : 0;
  const firstMove = Number(fields[5]) || 1;
  for (const [index, move] of moves.entries()) {
    const halfMove = initialHalfMove + index;
    const number = firstMove + Math.floor(halfMove / 2);
    const previousRow = result.at(-1);
    const row = previousRow?.number === number ? previousRow : { number };
    if (row !== previousRow) result.push(row);
    row[halfMove % 2 === 0 ? "white" : "black"] = move;
  }
  return result;
}

export function formatTimeControl(value?: string | null): string | undefined {
  if (!value || value === "-" || value === "?") return;
  const match = value.match(/^(\d+)(?:\+(\d+))?$/);
  if (!match) return value;
  const base = Number(match[1]);
  const increment = Number(match[2] ?? 0);
  if (!Number.isSafeInteger(base) || !Number.isSafeInteger(increment)) return value;
  const minutes = Math.floor(base / 60);
  const seconds = base % 60;
  const duration = minutes > 0 ? `${minutes} min${seconds ? ` ${seconds} sec` : ""}` : `${seconds} sec`;
  return duration + (increment > 0 ? ` + ${increment} sec` : "");
}
