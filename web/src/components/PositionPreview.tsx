import { createContext, useContext } from "react";
import { variationPositions } from "../chess";
import type { Highlight } from "../models";
import { Board } from "./Board";

export const PreviewContext = createContext<{ item?: Highlight; select: (item: Highlight) => void } | null>(null);

export function usePreview() { return useContext(PreviewContext); }

export function PositionPreview({ item, title, positive }: {
  item: Highlight; title: string; positive: boolean;
}) {
  const move = item.playedLine[0];
  const [, after] = variationPositions(item.fen, [move]);
  if (!after) return null;
  return <figure className="position-preview" aria-label="Position after the selected move">
    <Board fen={after} orientation={item.side} lastMove={move} ply={item.ply + 1} />
    <figcaption className={positive ? "review-strengths" : "review-improvements"}>
      <strong>{title}</strong>
      <b>{item.label}</b>
      <span>{item.side === "white" ? "White" : "Black"} at bottom</span>
    </figcaption>
  </figure>;
}
