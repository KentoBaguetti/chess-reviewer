import { useEffect, useLayoutEffect, useMemo, useRef, useState, type KeyboardEvent } from "react";
import { api } from "../api";
import { boardFromFen, boardSquares, isDark, pieceNames, type PieceType, type Square } from "../chess";
import type { Color, Highlight } from "../models";
import { BoardMarks } from "./BoardMarks";
import { MoveMark } from "./MoveVerdict";
import { PieceIcon } from "./PieceIcon";
import { useBoardInput, type BoardInput } from "./useBoardInput";
import { usePieceAnimation } from "./usePieceAnimation";

interface BoardProps extends BoardInput {
  showHints?: boolean;
  guideMove?: string;
  lastMove?: string;
  verdict?: Highlight["label"];
  ply?: number;
}

function useLegalDestinations(fen: string, enabled: boolean, source?: Square) {
  const [legal, setLegal] = useState<{ fen: string; moves: string[] }>();
  useEffect(() => {
    if (!enabled) return;
    const controller = new AbortController();
    api.legalMoves(fen, controller.signal).then((moves) => {
      if (!controller.signal.aborted && Array.isArray(moves)) setLegal({ fen, moves });
    }).catch(() => {
      // Hints are optional. A failed lookup must not block the board.
      if (!controller.signal.aborted) setLegal(undefined);
    });
    return () => controller.abort();
  }, [fen, enabled]);

  if (!enabled || !source || legal?.fen !== fen) return new Set<Square>();
  return new Set(legal.moves.filter((move) => move.startsWith(source)).map((move) => move.slice(2, 4)));
}

export function Board(props: BoardProps) {
  const { fen, orientation, lastMove, verdict, ply, onMove, guideMove, showHints = true, busy = false } = props;
  const position = useMemo(() => boardFromFen(fen), [fen]);
  const squares = useMemo(() => boardSquares(orientation), [orientation]);
  const input = useBoardInput(props, position, squares);
  const { grid, ghost, dropMove, turn, selected, drag, marks } = input;
  const source = drag?.from ?? selected;
  const destinations = useLegalDestinations(fen, showHints && Boolean(onMove) && !busy, source);
  usePieceAnimation({ position, orientation, ply, lastMove, squares, grid, dropMove });

  const pawnSelected = source && position.get(source)?.type === "p";
  const previous = [lastMove?.slice(0, 2), lastMove?.slice(2, 4)];
  const dragPiece = drag && position.get(drag.from);

  return (
    <div className="board-wrap">
      <div className="board" ref={grid} onContextMenu={onMove ? (event) => event.preventDefault() : undefined} role={onMove ? "group" : "img"} aria-label={`Chessboard, ${orientation} at bottom`}>
        {squares.map((square, index) => {
          const piece = position.get(square);
          const canGrab = Boolean(onMove && piece?.color === turn && !busy);
          // A diagonal pawn move is a capture even when its destination is empty.
          const capture = piece || (pawnSelected && source?.[0] !== square[0]);
          const hint = destinations.has(square) ? (capture ? "capture" : "move") : undefined;
          const className = [
            guideMove?.slice(2, 4) === square && "guide-target",
            marks.some((m) => m.from === square && m.to === square) && "marked-square",
            "square", isDark(square) ? "square-dark" : "square-light",
            previous.includes(square) && "last-move", (selected === square || drag?.from === square) && "selected-square",
            canGrab && "grabbable", drag?.over === square && "drop-square",
          ].filter(Boolean).join(" ");
          const label = `${square}, ${piece ? `${piece.color} ${pieceNames[piece.type]}` : "empty"}`;
          const contents = <>
            {hint && <span className={`legal-${hint}`} aria-hidden="true" />}
            {index % 8 === 0 && <span className="rank coordinate" aria-hidden="true">{square[1]}</span>}
            {index > 55 && <span className="file coordinate" aria-hidden="true">{square[0]}</span>}
            {piece && <span className={`piece-slot${drag?.from === square ? " piece-lifted" : ""}`} aria-hidden="true">
              <PieceIcon {...piece} />
            </span>}
          </>;
          if (!onMove) {
            const mark = square === lastMove?.slice(2, 4) ? verdict : undefined;
            return <div className={className} key={square} data-square={square} data-verdict={mark}>
              {contents}
              {mark && <MoveMark label={mark} />}
            </div>;
          }

          return <button
            key={square}
            type="button"
            className={className}
            data-square={square}
            aria-label={label}
            aria-description={hint && `Legal ${hint}`}
            {...input.squareProps(square, index)}
          >{contents}</button>;
        })}
        {guideMove && <BoardMarks squares={squares} marks={[{ from: guideMove.slice(0, 2), to: guideMove.slice(2, 4) }]} />}
        {onMove && marks.length > 0 && <BoardMarks squares={squares} marks={marks} />}
        {onMove && <div className="drag-piece" aria-hidden="true" ref={ghost}>
          {dragPiece && <PieceIcon {...dragPiece} />}
        </div>}
      </div>
      {input.promotion && <PromotionDialog {...input.promotion} />}
    </div>
  );
}

function PromotionDialog({ color, onChoose, onCancel }: {
  color: Color; onChoose: (type: PieceType) => void; onCancel: () => void;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  useLayoutEffect(() => {
    const element = dialog.current!;
    element.showModal();
    element.querySelector("button")?.focus();
    return () => element.close();
  }, []);
  function handleKeys(event: KeyboardEvent<HTMLDialogElement>) {
    event.stopPropagation();
    if (event.key !== "Tab") return;
    const buttons = event.currentTarget.querySelectorAll("button");
    const first = buttons[0];
    const last = buttons[buttons.length - 1];
    if (event.target === (event.shiftKey ? first : last)) {
      event.preventDefault();
      (event.shiftKey ? last : first).focus();
    }
  }
  return <div className="promotion-overlay">
    <dialog ref={dialog} aria-label="Choose promotion" onCancel={onCancel} onKeyDown={handleKeys}>
      <strong>Promote pawn</strong>
      <div className="promotion-options">
        {(["q", "r", "b", "n"] as const).map((type) =>
          <button key={type} type="button" aria-label={pieceNames[type]} autoFocus={type === "q"} onClick={() => onChoose(type)}>
            <PieceIcon color={color} type={type} />
          </button>,
        )}
      </div>
      <button type="button" className="text-button" onClick={onCancel}>Cancel</button>
    </dialog>
  </div>;
}
