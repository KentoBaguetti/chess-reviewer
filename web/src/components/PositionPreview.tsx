import { createContext, useContext } from "react";
import { variationPositions } from "../chess";
import type { Highlight } from "../models";
import { MoveVerdict } from "./MoveVerdict";
import { Board } from "./Board";

export const PreviewContext = createContext<{ item?: Highlight; select: (item: Highlight) => void } | null>(null);

export function usePreview() { return useContext(PreviewContext); }

export function PositionPreview({ item, title }: {
  item: Highlight; title: string;
}) {
  const move = item.playedLine[0];
  const [, after] = variationPositions(item.fen, [move]);
  if (!after) return null;
  return <figure className="position-preview" aria-label="Position after the selected move">
    <Board fen={after} orientation={item.side} lastMove={move} verdict={item.label} ply={item.ply + 1} />
    <figcaption>
      <strong>{title}</strong>
      <MoveVerdict label={item.label} />
      <span className="preview-side">{item.side === "white" ? "White" : "Black"} at bottom</span>
    </figcaption>
    <p>{item.explanation}</p>
  </figure>;
}
