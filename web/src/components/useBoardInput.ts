import { useLayoutEffect, useRef, useState, type ComponentPropsWithRef, type KeyboardEvent, type PointerEvent } from "react";
import { isPromotion, type Piece, type PieceType, type Square } from "../chess";
import type { Color } from "../models";
import type { Mark } from "./BoardMarks";

export interface BoardInput {
  fen: string;
  orientation: Color;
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

function withoutMark(marks: Mark[], mark: Mark) {
  return marks.filter((m) => m.from !== mark.from || m.to !== mark.to);
}

export function useBoardInput(
  { fen, orientation, onMove, busy, focusOnMount }: BoardInput,
  position: ReadonlyMap<Square, Piece>,
  squares: Square[],
) {
  const interactive = Boolean(onMove);
  const turn = fen.split(" ")[1] === "b" ? "black" : "white";
  const [focus, setFocus] = useState<Square>(orientation === "white" ? "e2" : "e7");
  const [selection, setSelection] = useState<{ fen: string; square: Square }>();
  const [promotion, setPromotion] = useState<Promotion>();
  const [drag, setDrag] = useState<{ from: Square; over?: Square }>();
  const [marks, setMarks] = useState<Mark[]>([]);
  const [preview, setPreview] = useState<Mark>();

  const grid = useRef<HTMLDivElement>(null);
  const ghost = useRef<HTMLDivElement>(null);
  const squareButtons = useRef<Record<string, HTMLButtonElement | null>>({});
  const initialFocus = useRef(focusOnMount);
  const pointer = useRef<Drag>(undefined);
  const dropMove = useRef<string>(undefined);
  const skipClick = useRef(false);
  const selected = selection?.fen === fen ? selection.square : undefined;
  const visibleMarks = preview ? [...withoutMark(marks, preview), preview] : marks;

  useLayoutEffect(() => {
    if (initialFocus.current && grid.current?.getClientRects().length) {
      squareButtons.current[focus]?.focus({ preventScroll: true });
      grid.current.scrollIntoView({ block: "nearest" });
    }
    initialFocus.current = false;
  }, [focus]);

  useLayoutEffect(() => {
    setMarks((current) => current.length ? [] : current);
    setSelection(undefined);
  }, [fen, interactive]);

  useLayoutEffect(() => {
    pointer.current = undefined;
    setDrag(undefined);
    setPreview(undefined);
  }, [fen, orientation, busy, interactive]);

  function play(from: Square, to: Square, dropped = false) {
    if (!onMove || busy || from === to) return;
    const piece = position.get(from);
    if (!piece || piece.color !== turn || position.get(to)?.color === turn) return;
    setSelection(undefined);
    if (dropped) dropMove.current = from + to;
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
    const to = commit ? target(event, current) : undefined;
    if (current.drawing) {
      setPreview(undefined);
      if (to) setMarks((existing) => {
        const mark = { from: current.from, to };
        const rest = withoutMark(existing, mark);
        return rest.length === existing.length ? [...rest, mark] : rest;
      });
      return;
    }
    if (!current.active) return;
    skipClick.current = true;
    setDrag(undefined);
    if (to) play(current.from, to, true);
  }

  function squareProps(square: Square, index: number): ComponentPropsWithRef<"button"> {
    return {
      "aria-pressed": selected === square ? true : undefined,
      tabIndex: square === focus ? 0 : -1,
      ref: (element) => { squareButtons.current[square] = element; },
      onFocus: () => setFocus(square),
      onClick: (event) => {
        if (skipClick.current && event.detail > 0) {
          skipClick.current = false;
          return;
        }
        if (marks.length) setMarks([]);
        if (!drag) choose(square);
      },
      onKeyDown: (event) => navigate(event, index),
      onPointerDown: (event) => pickup(event, square),
      onPointerMove: track,
      onPointerUp: (event) => release(event, true),
      onPointerCancel: cancelPointer,
      onLostPointerCapture: cancelPointer,
    };
  }

  function cancelPointer(event: PointerEvent) {
    release(event, false);
  }

  function choosePromotion(type: PieceType) {
    if (!promotion) return;
    setPromotion(undefined);
    if (dropMove.current) dropMove.current += type;
    onMove?.(promotion.from + promotion.to + type);
  }

  return {
    grid, ghost, dropMove, turn, selected, drag, marks: visibleMarks, squareProps,
    promotion: promotion?.fen === fen ? {
      color: promotion.color, onCancel: () => setPromotion(undefined), onChoose: choosePromotion,
    } : undefined,
  };
}
