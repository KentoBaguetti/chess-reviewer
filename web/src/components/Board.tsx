import { useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import type { KeyboardEvent, PointerEvent } from "react";
import { boardFromFen, boardSquares, isDark, isPromotion, pieceNames, pieceShifts } from "../chess";
import type { Piece, PieceType, Square } from "../chess";
import { MoveMark } from "./MoveVerdict";
import type { Color, Highlight } from "../models";
import { api } from "../api";
import { PieceIcon } from "./PieceIcon";
import { BoardMarks, type Mark } from "./BoardMarks";

interface BoardProps {
  showHints?: boolean;
  guideMove?: string;
  fen: string;
  orientation: Color;
  lastMove?: string;
  verdict?: Highlight["label"];
  ply?: number;
  onMove?: (uci: string) => void;
  busy?: boolean;
  focusOnMount?: boolean;
}

interface Promotion { from: Square; to: Square; color: Color; fen: string }
interface Drag {
  drawing: boolean;
  id: number;
  from: Square;
  startX: number;
  startY: number;
  left: number;
  top: number;
  width: number;
  height: number;
  active: boolean;
  over?: Square;
}

export function Board({ fen, orientation, lastMove, verdict, ply, onMove, focusOnMount, guideMove, showHints = true, busy = false }: BoardProps) {
  const position = useMemo(() => boardFromFen(fen), [fen]);
  const squares = useMemo(() => boardSquares(orientation), [orientation]);
  const [focus, setFocus] = useState<Square>(orientation === "white" ? "e2" : "e7");
  const [selection, setSelection] = useState<{ fen: string; square: Square }>();
  const [promotion, setPromotion] = useState<Promotion>();
  const [drag, setDrag] = useState<{ from: Square; over?: Square }>();
  const [marks, setMarks] = useState<Mark[]>([]);
  const [preview, setPreview] = useState<Mark>();
  const [legal, setLegal] = useState<{ fen: string; moves: string[] }>();
  const interactive = Boolean(onMove);
  const hintsEnabled = showHints && interactive && !busy;
  useEffect(() => {
    if (!hintsEnabled) return;
    const controller = new AbortController();
    api.legalMoves(fen, controller.signal).then((moves) => {
      if (!controller.signal.aborted && Array.isArray(moves)) setLegal({ fen, moves });
    }).catch(() => {
      // Hints are optional. A failed lookup must not block the board.
      if (!controller.signal.aborted) setLegal(undefined);
    });
    return () => controller.abort();
  }, [fen, hintsEnabled]);

  const grid = useRef<HTMLDivElement>(null);
  const ghost = useRef<HTMLDivElement>(null);
  const squareButtons = useRef<Record<string, HTMLButtonElement | null>>({});
  const initialFocus = useRef(focusOnMount);
  useLayoutEffect(() => {
    if (initialFocus.current && grid.current?.getClientRects().length) {
      squareButtons.current[focus]?.focus({ preventScroll: true });
      grid.current.scrollIntoView({ block: "nearest" });
    }
    initialFocus.current = false;
  }, [focus]);
  const pointer = useRef<Drag>(undefined);
  const dropMove = useRef<string>(undefined);
  const skipClick = useRef(false);
  const prior = useRef<{ position: ReadonlyMap<Square, Piece>; orientation: Color; ply?: number; lastMove?: string }>(undefined);
  const selected = selection?.fen === fen ? selection.square : undefined;
  const source = drag?.from ?? selected;
  const destinations = new Set(hintsEnabled && source && legal?.fen === fen
    ? legal.moves.filter((move) => move.startsWith(source)).map((move) => move.slice(2, 4)) : []);
  const pawnSelected = source && position.get(source)?.type === "p";
  const visibleMarks = preview ? [...marks.filter((m) => m.from !== preview.from || m.to !== preview.to), preview] : marks;

  useLayoutEffect(() => {
    setMarks((current) => current.length ? [] : current);
    setSelection(undefined);
  }, [fen, interactive]);

  useLayoutEffect(() => {
    pointer.current = undefined;
    setDrag(undefined);
    setPreview(undefined);
  }, [fen, orientation, busy, interactive]);

  const turn = fen.split(" ")[1] === "b" ? "black" : "white";
  const previous = [lastMove?.slice(0, 2), lastMove?.slice(2, 4)];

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
  }, [position, orientation, ply, lastMove, squares]);

  function play(from: Square, to: Square) {
    if (!onMove || busy || from === to) return;
    const piece = position.get(from);
    if (!piece || piece.color !== turn || position.get(to)?.color === turn) return;
    setSelection(undefined);
    if (isPromotion(piece, to)) {
      setPromotion({ from, to, color: piece.color, fen });
    } else {
      onMove(from + to);
    }
  }

  function choose(square: Square) {
    if (busy) return;
    if (position.get(square)?.color === turn) {
      setSelection(selected === square ? undefined : { fen, square });
    } else if (selected) {
      play(selected, square);
    }
  }

  function navigate(event: KeyboardEvent, index: number) {
    if (event.key === "Escape") {
      setSelection(undefined);
      setPreview(undefined);
      setMarks([]);
      if (pointer.current) {
        pointer.current = undefined;
        skipClick.current = true;
        setDrag(undefined);
      }
      return;
    }
    const row = Math.floor(index / 8);
    const column = index % 8;
    const next = event.key === "ArrowRight" && column < 7 ? index + 1
      : event.key === "ArrowLeft" && column > 0 ? index - 1
      : event.key === "ArrowUp" && row > 0 ? index - 8
      : event.key === "ArrowDown" && row < 7 ? index + 8 : index;
    if (event.key.startsWith("Arrow")) event.preventDefault();
    if (next !== index) squareButtons.current[squares[next]]?.focus();
  }

  function pickup(event: PointerEvent<HTMLButtonElement>, square: Square) {
    skipClick.current = false;
    dropMove.current = undefined;
    if (!event.isPrimary || !grid.current || busy || pointer.current) return;
    const drawing = event.button === 2;
    if (!drawing) {
      if (event.button !== 0) return;
      if (marks.length) setMarks([]);
      if (position.get(square)?.color !== turn) return;
    }
    const board = grid.current;
    const edges = board.getBoundingClientRect();
    pointer.current = {
      drawing, id: event.pointerId, from: square, startX: event.clientX, startY: event.clientY,
      left: edges.left + board.clientLeft, top: edges.top + board.clientTop,
      width: board.clientWidth, height: board.clientHeight, active: false,
    };
    event.currentTarget.setPointerCapture(event.pointerId);
  }

  function target(event: PointerEvent, current: Drag): Square | undefined {
    const column = Math.floor((event.clientX - current.left) * 8 / current.width);
    const row = Math.floor((event.clientY - current.top) * 8 / current.height);
    if (column >= 0 && column < 8 && row >= 0 && row < 8) return squares[row * 8 + column];
  }

  function track(event: PointerEvent) {
    const current = pointer.current;
    if (!current || current.id !== event.pointerId || !ghost.current) return;
    if (!current.active && Math.hypot(event.clientX - current.startX, event.clientY - current.startY) < 4) return;
    const hovered = target(event, current);
    if (current.drawing) {
      if (current.over !== hovered) {
        current.over = hovered;
        setPreview(hovered && hovered !== current.from ? { from: current.from, to: hovered } : undefined);
      }
      return;
    }
    const over = position.get(hovered ?? "")?.color === turn ? undefined : hovered;
    ghost.current.style.transform = `translate(${event.clientX - current.left}px, ${event.clientY - current.top}px)`;
    if (!current.active || current.over !== over) {
      current.active = true;
      current.over = over;
      setDrag({ from: current.from, over });
    }
  }

  function release(event: PointerEvent, commit: boolean) {
    const current = pointer.current;
    if (!current || current.id !== event.pointerId) return;
    pointer.current = undefined;
    if (current.drawing) {
      setPreview(undefined);
      const to = commit && target(event, current);
      if (to) setMarks((existing) => {
        const rest = existing.filter((m) => m.from !== current.from || m.to !== to);
        return rest.length === existing.length ? [...rest, { from: current.from, to }] : rest;
      });
      return;
    }
    if (!current.active) return;
    skipClick.current = true;
    setDrag(undefined);
    const to = commit ? target(event, current) : undefined;
    if (to && to !== current.from && position.get(to)?.color !== turn) {
      dropMove.current = current.from + to;
      play(current.from, to);
    }
  }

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
            aria-pressed={selected === square ? true : undefined}
            tabIndex={square === focus ? 0 : -1}
            ref={(element) => { squareButtons.current[square] = element; }}
            onFocus={() => setFocus(square)}
            onClick={(event) => {
              if (skipClick.current && event.detail > 0) {
                skipClick.current = false;
                return;
              }
              if (marks.length) setMarks([]);
              if (!drag) choose(square);
            }}
            onKeyDown={(event) => navigate(event, index)}
            onPointerDown={(event) => pickup(event, square)}
            onPointerMove={track}
            onPointerUp={(event) => release(event, true)}
            onPointerCancel={(event) => release(event, false)}
            onLostPointerCapture={(event) => release(event, false)}
          >{contents}</button>;
        })}
        {guideMove && <BoardMarks squares={squares} marks={[{ from: guideMove.slice(0, 2), to: guideMove.slice(2, 4) }]} />}
        {onMove && visibleMarks.length > 0 && <BoardMarks squares={squares} marks={visibleMarks} />}
        {onMove && <div className="drag-piece" aria-hidden="true" ref={ghost}>
          {dragPiece && <PieceIcon {...dragPiece} />}
        </div>}
      </div>
      {promotion?.fen === fen && <PromotionDialog promotion={promotion} onCancel={() => setPromotion(undefined)} onChoose={(type) => {
        setPromotion(undefined);
        if (dropMove.current) dropMove.current += type;
        onMove?.(promotion.from + promotion.to + type);
      }} />}
    </div>
  );
}

function PromotionDialog({ promotion, onChoose, onCancel }: {
  promotion: Promotion; onChoose: (type: PieceType) => void; onCancel: () => void;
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
            <PieceIcon color={promotion.color} type={type} />
          </button>,
        )}
      </div>
      <button type="button" className="text-button" onClick={onCancel}>Cancel</button>
    </dialog>
  </div>;
}
