import { useLayoutEffect, useRef, type RefObject } from "react";
import { pieceShifts, type Piece, type Square } from "../chess";
import type { Color } from "../models";

interface Frame {
  position: ReadonlyMap<Square, Piece>;
  orientation: Color;
  ply?: number;
  lastMove?: string;
}

interface AnimationOptions extends Frame {
  squares: Square[];
  grid: RefObject<HTMLDivElement | null>;
  dropMove: RefObject<string | undefined>;
}

export function usePieceAnimation({ position, orientation, ply, lastMove, squares, grid, dropMove }: AnimationOptions) {
  const prior = useRef<Frame>(undefined);

  useLayoutEffect(() => {
    const before = prior.current;
    prior.current = { position, orientation, ply, lastMove };
    const dropped = dropMove.current;
    dropMove.current = undefined;
    if (before?.ply === undefined || ply === undefined || before.orientation !== orientation ||
      Math.abs(ply - before.ply) !== 1 || window.matchMedia("(prefers-reduced-motion: reduce)").matches) return;

    const reverse = ply < before.ply;
    const move = reverse ? before.lastMove : lastMove;
    if (!move) return;
    const moving = pieceShifts(move, reverse ? position : before.position, reverse);
    const animations = moving.flatMap(({ from, to }, index) => {
      if (index === 0 && dropped === move) return [];
      const square = grid.current?.querySelector<HTMLElement>(`[data-square="${to}"]`);
      const piece = square?.querySelector<HTMLElement>(".piece-slot");
      if (!piece || !square || !before.position.has(from) || !position.has(to)) return [];
      const start = squares.indexOf(from);
      const end = squares.indexOf(to);
      const x = (start % 8 - end % 8) * 100;
      const y = (Math.floor(start / 8) - Math.floor(end / 8)) * 100;
      square.classList.add("moving-square");
      const animation = piece.animate([
        { transform: `translate(${x}%, ${y}%)` },
        { transform: "translate(0, 0)" },
      ], { duration: 155, easing: "cubic-bezier(.18, .7, .28, 1)" });
      animation.onfinish = () => square.classList.remove("moving-square");
      return [{ animation, square }];
    });
    return () => {
      for (const { animation, square } of animations) {
        animation.cancel();
        square.classList.remove("moving-square");
      }
    };
  }, [position, orientation, ply, lastMove, squares, grid, dropMove]);
}
