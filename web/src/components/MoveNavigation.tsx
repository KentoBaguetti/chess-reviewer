import type { KeyboardEvent, ReactNode } from "react";

interface Navigation {
  ply: number;
  last: number;
  goTo: (ply: number) => void;
}

interface Shortcuts extends Navigation {
  onBack?: () => void;
  jumps?: { previous: number; next: number };
  allowFromInputs?: boolean;
}

export function moveShortcuts({ ply, last, goTo, onBack, jumps, allowFromInputs }: Shortcuts) {
  return (event: KeyboardEvent) => {
    if (event.defaultPrevented || event.altKey || event.ctrlKey || event.metaKey) return;
    if (!allowFromInputs && (event.target as HTMLElement).closest("select, input, textarea")) return;

    const jump = event.shiftKey && jumps;
    switch (event.key) {
      case "Home": goTo(0); break;
      case "End": goTo(last); break;
      case "ArrowLeft": goTo(jump ? jump.previous : ply - 1); break;
      case "ArrowRight": goTo(jump ? jump.next : ply + 1); break;
      case "Escape":
        if (!onBack) return;
        onBack();
        break;
      default: return;
    }
    event.preventDefault();
  };
}

interface ControlProps extends Navigation {
  keepFocus?: boolean;
}

interface StepProps extends ControlProps {
  variation?: string;
  children?: ReactNode;
}

// Guided review keeps keyboard focus on the button when it reaches a boundary.
function boundary(disabled: boolean, keepFocus?: boolean) {
  return keepFocus ? { "aria-disabled": disabled } : { disabled };
}

export function MoveSteps({ ply, last, goTo, keepFocus, variation, children }: StepProps) {
  const suffix = variation ? ` in ${variation}` : "";
  return <>
    <button type="button" className="secondary" aria-label={`Previous move${suffix}`}
      title={variation ? undefined : "Previous move (←)"}
      {...boundary(ply === 0, keepFocus)} onClick={() => goTo(ply - 1)}>←</button>
    {children}
    <button type="button" className="secondary" aria-label={`Next move${suffix}`}
      title={variation ? undefined : "Next move (→)"}
      {...boundary(ply >= last, keepFocus)} onClick={() => goTo(ply + 1)}>→</button>
  </>;
}

export function GameSteps({ ply, last, goTo, keepFocus }: ControlProps) {
  return <>
    <button type="button" className="secondary" aria-label="First position" title="First position (Home)"
      {...boundary(ply === 0, keepFocus)} onClick={() => goTo(0)}>⏮</button>
    <MoveSteps ply={ply} last={last} goTo={goTo} keepFocus={keepFocus} />
    <button type="button" className="secondary" aria-label="Final position" title="Final position (End)"
      {...boundary(ply >= last, keepFocus)} onClick={() => goTo(last)}>⏭</button>
  </>;
}

export function LineMoves({ label, moves, ply, goTo }: Omit<Navigation, "last"> & { label: string; moves: string[] }) {
  return <div className="decision-line" role="group" aria-label={label}>
    {moves.map((move, i) => <button type="button" key={i}
      aria-current={ply === i + 1 ? "step" : undefined} onClick={() => goTo(i + 1)}>{move}</button>)}
  </div>;
}
