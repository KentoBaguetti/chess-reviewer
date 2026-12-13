import { useState } from "react";
import { api } from "../api";
import { boardFromFen, pieceNames, variationPositions } from "../chess";
import type { Color, Highlight } from "../models";
import { useResource } from "../resources";
import { Board } from "./Board";
import "./ReviewRetry.css";

interface RetryProps {
  item: Highlight;
  orientation: Color;
  onBack: () => void;
}

// The review has already shown the solution. Keep retries out of graded attempts.
export function ReviewRetry({ item, orientation, onBack }: RetryProps) {
  const legal = useResource((signal) => api.legalMoves(item.fen, signal), item.fen);
  const [hint, setHint] = useState(0);
  const [move, setMove] = useState<string>();
  const [revealed, setRevealed] = useState(false);
  const [error, setError] = useState("");
  const target = item.alternativeLine[0];
  const origin = target.slice(0, 2);
  const piece = boardFromFen(item.fen).get(origin);
  const side = item.side === "white" ? "White" : "Black";
  const shown = revealed ? target : move;
  const solved = move === target;

  function play(uci: string) {
    // Both saved lines were checked by legal replay. Other moves require
    // the local rules service because variationPositions only animates them.
    if (uci !== target && uci !== item.playedLine[0]) {
      if (!Array.isArray(legal.value)) {
        setError(legal.loading ? "Checking legal moves. Try again in a moment." : "Couldn’t check this move. Reconnect to Chess Lab and retry.");
        return;
      }
      if (!legal.value.includes(uci)) {
        setError("That move isn’t legal. Try again.");
        return;
      }
    }
    setError("");
    setMove(uci);
  }

  function reset() {
    setMove(undefined);
    setRevealed(false);
    setHint(0);
    setError("");
    if (legal.error) legal.reload();
  }

  return <section className="prompt-session review-retry" aria-label="Assisted retry">
    <div className="prompt-board">
      <div className="section-heading">
        <h2>{shown ? (revealed ? "Recommended move" : "Your move") : `${side} to move`}</h2>
        <span>Assisted retry</span>
      </div>
      <Board key={shown ? "answer" : "attempt"} orientation={orientation} focusOnMount
        fen={shown ? variationPositions(item.fen, [shown])[1] : item.fen}
        lastMove={shown} onMove={shown ? undefined : play} showHints={false} />
    </div>
    <div className="retry-guide">
      <div role="status" aria-atomic="true">
        {revealed || solved ? <>
          <h2>{revealed ? "Stockfish recommends" : "You found the recommended move."}</h2>
          <strong className="retry-move">{item.alternativeSAN[0]}</strong>
          <p>{item.explanation}</p>
        </> : move ? <>
          <h2>That move differs from the recommendation.</h2>
          <p>{move === item.playedLine[0] ? `You played ${item.playedSAN[0]} in the game. Try a different idea.`
            : "This move is legal. The review doesn’t have a score for it."}</p>
        </> : <>
          <h2>Find a stronger move</h2>
          <p>{hint === 0 ? "Play a move on the board." : hint === 1
            ? `Look for a move with your ${piece ? pieceNames[piece.type] : "piece"}.`
            : `Start from ${origin}.`}</p>
        </>}
      </div>
      {error && <p role="alert" className="notice notice-error">{error}</p>}
      <div className="action-row">
        {shown ? <button type="button" key={shown} className="primary" autoFocus onClick={reset}>Try again</button>
          : hint < 2 && <button type="button" className="secondary" onClick={() => {
            setHint(hint + 1);
            setError("");
          }}>{hint ? "Another hint" : "Hint"}</button>}
        {!solved && !revealed && <button type="button" className="secondary" onClick={() => {
          setError("");
          setRevealed(true);
        }}>Reveal move</button>}
        {error && legal.error !== undefined && <button type="button" className="secondary" onClick={reset}>Retry connection</button>}
      </div>
      <p className="muted">Ungraded. Your practice history and schedule stay the same.</p>
      <button type="button" className="text-button" onClick={onBack}>Return to game</button>
    </div>
  </section>;
}
