import type { Highlight } from "../models";
import "./MoveVerdict.css";

type Label = Highlight["label"];

const symbols = {
  Great: "!", Inaccuracy: "?!", Mistake: "?", Blunder: "??",
};

export function MoveMark({ label }: { label: Label }) {
  return <span className="move-mark" data-verdict={label} aria-hidden="true">
    {label === "Best" ? <svg viewBox="0 0 24 24" fill="currentColor">
      <path d="M12 1 15 8 23 9 17 14 19 22 12 18 5 22 7 14 1 9 9 8Z" />
    </svg> : label === "Excellent" ? <svg viewBox="0 0 24 24" fill="none">
      <path d="m4 12 5 5 11-11" stroke="currentColor" strokeWidth="4" strokeLinecap="round" strokeLinejoin="round" />
    </svg> : symbols[label]}
  </span>;
}

export function MoveVerdict({ label }: { label: Label }) {
  return <span className="move-verdict" data-verdict={label}><MoveMark label={label} />{label}</span>;
}
