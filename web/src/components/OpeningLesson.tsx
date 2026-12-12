import { useEffect, useRef, useState } from "react";
import { api } from "../api";
import { initialFen, moveGroups, variationPositions } from "../chess";
import { ApiError, errorMessage } from "../errors";
import type { OpeningProgress, OpeningUpdate } from "../models";
import { Link } from "../navigation";
import { active, lineKey, options, positionKey, randomReply, uniqueMoves } from "../repertoire";
import type { Book, Branch, Repair } from "../repertoire";
import { Board } from "./Board";
import { playHref } from "./Play";

export type Mode = "learn" | "recall" | "random" | "explore";
const modes: [Mode, string][] = [["learn", "Learn"], ["recall", "Recall"], ["random", "Random opponent"], ["explore", "Explore"]];
type LessonProps = {
  book: Book;
  lineId: string;
  profile: OpeningProgress;
  mode: Mode;
  save: (update: OpeningUpdate) => void;
  onMode?: (mode: Mode) => void;
  onLine?: (id: string) => void;
  card?: Branch;
  repair?: Repair;
  onNext?: (correct: boolean) => void;
};
type Move = [uci: string, san: string];
type Position = { lineId: string; ply: number; moves: Move[]; fen: string };
type Assessment = { message: string; fen?: string; loss?: number; san?: string };

export function OpeningLesson({ book, lineId, profile, mode, save, onMode, onLine, card, repair, onNext }: LessonProps) {
  const { opening, routes } = book;
  const firstPly = opening.color === "white" ? 0 : 1;
  function at(id: string, ply: number): Position {
    const route = routes.find((r) => r.line.id === id)!;
    return { lineId: id, ply, moves: route.line.moves.slice(0, ply), fen: route.positions[ply] };
  }
  const [pos, setPos] = useState(() => at(lineId, card?.ply ?? (mode === "explore" ? 0 : firstPly)));
  const [help, setHelp] = useState<"hint" | "move">();
  const assisted = useRef(new Set<string>());
  const [missed, setMissed] = useState(false);
  const [solved, setSolved] = useState<{ clean: boolean; hint: string }>();
  const [assessment, setAssessment] = useState<Assessment>();
  const [checking, setChecking] = useState(false);
  const [bookNote, setBookNote] = useState("");
  const request = useRef<AbortController | undefined>(undefined);
  const route = routes.find((r) => r.line.id === pos.lineId)!;
  const step = route.steps[pos.ply];
  const exploring = mode === "explore";
  const random = mode === "random";
  const finished = !step || solved !== undefined;
  const replying = !exploring && !finished && !step.player;
  const recall = mode === "recall" || random;
  const playable = !finished && !exploring;
  const player = opening.color === "white" ? "White" : "Black";
  const branches = options(book, pos.fen, profile);
  const choices = uniqueMoves(branches);
  const played = moveGroups(pos.moves.map(([, san]) => san), initialFen);
  const trainingKey = lineKey(opening, route.line);
  const enabled = profile.choices[trainingKey] !== "off";
  const bookMoves = book.nodes.get(opening.id + "/" + positionKey(pos.fen)) ?? [];
  const playLink = (fen: string) => playHref({ fen, playerColor: opening.color });

  useEffect(() => () => request.current?.abort(), []);

  function reset() {
    request.current?.abort();
    setChecking(false);
    setHelp(undefined);
    setMissed(false);
    setAssessment(undefined);
    setBookNote("");
    setSolved(undefined);
  }
  function jump(id: string, ply: number) {
    reset();
    setPos(at(id, ply));
  }
  function restart(next = mode) {
    const available = routes.filter((r) => active(r.steps[0], profile));
    const id = next === "random" && available.length
      ? available[Math.floor(Math.random() * available.length)].line.id : pos.lineId;
    jump(id, card?.ply ?? (next === "explore" ? 0 : firstPly));
  }
  function switchMode(next: Mode) {
    if (next === mode) return;
    onMode?.(next);
    if (exploring || random || next === "random" || next === "explore" || finished) restart(next);
    else {
      setHelp(undefined);
      assisted.current.add(step.key); // Switching away from an exposed hint cannot earn first-try credit.
    }
  }
  function advance(branch: Branch) {
    const fen = variationPositions(pos.fen, [branch.move])[1];
    setPos({ lineId: branch.line.id, ply: branch.ply + 1, fen,
      moves: [...pos.moves, [branch.move, branch.san]] });
    setHelp(undefined);
    setAssessment(undefined);
    setMissed(false);
  }

  useEffect(() => {
    if (!replying) return;
    // Pick only after the player's actual move. Branches sharing a
    // position can come from different move orders.
    const reply = random && branches.length ? randomReply(branches, profile) : step;
    const timer = window.setTimeout(() => advance(reply), 320);
    return () => window.clearTimeout(timer);
  }, [pos, replying, random]);

  function recordAnswer(hint: string) {
    const clean = !assisted.current.has(step.key) && !missed && !help;
    assisted.current.delete(step.key);
    if (recall) save({ key: step.key, grade: missed ? "miss" : clean ? "correct" : "hint" });
    if (card) setSolved({ clean, hint });
  }

  function accept(branch: Branch) {
    request.current?.abort();
    setChecking(false);
    recordAnswer(branch.hint);
    setBookNote(branch.line.id === route.line.id ? "" : "Book move · " + branch.line.name);
    advance(branch);
  }

  async function play(move: string) {
    if (!playable || replying || checking) return;
    const branch = move === step.move && (!random || enabled) ? step : choices.find((item) => item.move === move);
    if (branch) {
      accept(branch);
      return;
    }
    request.current?.abort();
    const control = new AbortController();
    request.current = control;
    setChecking(true);
    setAssessment({ message: "That move is outside this line. Checking with Stockfish…" });
    try {
      const result = await api.evaluateOpening(pos.fen, move, control.signal);
      if (control.signal.aborted) return;
      const transposition = options(book, result.fen, profile)[0];
      if (transposition) {
        recordAnswer("This move reaches a familiar position by another move order.");
        setMissed(false);
        setPos({ fen: result.fen, ply: transposition.ply, lineId: transposition.line.id,
          moves: [...pos.moves, [move, result.san]] });
        setBookNote("Transposition · " + transposition.line.name);
        setAssessment(undefined);
        setHelp(undefined);
        return;
      }
      setMissed(true);
      if (recall) save({ key: step.key, grade: "miss" });
      const message = result.loss >= .15 ? "Mistake" : result.loss >= .05 ? "Inaccuracy" : "Good alternative";
      setAssessment({ ...result, message });
    } catch (problem) {
      if (control.signal.aborted) return;
      const illegal = problem instanceof ApiError && problem.code === "illegal_move";
      if (!illegal) {
        setMissed(true);
        if (recall) save({ key: step.key, grade: "miss" });
      }
      setAssessment({ message: illegal ? "Illegal move. Try another square." :
        "That move is outside this line. " + errorMessage(problem) });
    } finally {
      if (!control.signal.aborted) setChecking(false);
    }
  }

  const target = step && (help === "move" || exploring) ? step.move : undefined;
  return <>
    {!card && <div className="review-toolbar opening-toolbar">
      {random && !finished ? <span>Opponent chooses replies</span> : <label className="player-select">Variation
        <select value={pos.lineId} disabled={random || checking} onChange={(event) => {
          const id = event.target.value;
          jump(id, exploring ? 0 : firstPly);
          onLine?.(id);
        }}>
          {routes.map(({ line }) => <option key={line.id} value={line.id}>{line.name}</option>)}
        </select>
      </label>}
      <div className="action-row" role="group" aria-label="Lesson mode">
        {modes.map(([id, label]) => <button className="secondary toggle" type="button" key={id}
          disabled={checking || (id === "random" && !routes.some((r) => active(r.steps[0], profile)))}
          aria-pressed={mode === id} onClick={() => switchMode(id)}>{label}</button>)}
      </div>
    </div>}
    <div className="prompt-session opening-session">
      <div className="prompt-board">
        <header className="section-heading"><h2>{exploring ? "Explore moves" : "Play " + player}</h2>
          <span>{exploring ? (pos.fen.split(" ")[1] === "w" ? "White" : "Black") + " to move" :
            finished ? "Complete" : replying ? "Opponent’s turn" : card || random ? "Your turn" :
              `Your move ${Math.floor(pos.ply / 2) + 1} of ${route.line.hints.length}`}</span>
        </header>
        <Board fen={pos.fen} orientation={opening.color} ply={pos.moves.length} lastMove={pos.moves.at(-1)?.[0]}
          onMove={playable ? (move) => void play(move) : undefined} busy={replying || checking}
          guideMove={target} showHints={!recall} />
      </div>
      <section className="feedback-panel opening-guide" aria-label="Opening guide">
        {exploring ? <>
          <h2>{route.line.name}</h2>
          <p>{step?.player ? step.hint : step ? "Choose an opponent reply to explore its continuation." : route.line.plan}</p>
          <div className="book-branches">{uniqueMoves(bookMoves).map((b) =>
            <button type="button" key={b.move} className="secondary" onClick={() => {
              const choice = step?.move === b.move ? step : b;
              jump(choice.line.id, choice.ply + 1);
            }}><strong>{b.san}</strong>{b.move === step?.move ? route.line.name : b.line.name}</button>)}</div>
          <div className="action-row">
            <button className="secondary" type="button" disabled={!pos.ply} onClick={() => jump(pos.lineId, pos.ply - 1)}>Previous move</button>
            {step && <button className="secondary" type="button" onClick={() => jump(pos.lineId, pos.ply + 1)}>Next move</button>}
            {step?.player && <button type="button" className="primary" onClick={() => {
              onMode?.("recall"); assisted.current.add(step.key);
            }}>Practice from here</button>}
          </div>
        </> : <>
          <h2>{finished ? card ? solved?.clean ? "Recalled" : "Position complete" : "Line complete" : recall ? "Recall the next move" : "Find the next move"}</h2>
          <div className="opening-instruction" role="status">
            {bookNote && <p className="complete-mark">{bookNote}</p>}
            {finished ? <>
              <p>{card ? solved?.hint : route.line.plan}</p>
              {repair && <p>In your game you played {repair.game.moves[repair.ply].uci}. <Link href={`/games/${encodeURIComponent(repair.game.id)}?ply=${repair.ply}`}>Replay the position</Link></p>}
              {card && profile.cards[card.key] && <p>Next review · {profile.cards[card.key].due <= profile.today ? "Later today" : profile.cards[card.key].due}</p>}
            </> : replying ? <p>Playing the reply…</p> : <>
              {(!recall || help) && <p>{step.hint}</p>}
              {help === "move" && <p><strong>{step.san}</strong> · {step.move.slice(0, 2)} to {step.move.slice(2, 4)}</p>}
              {assessment && <div className="book-evaluation">
                <strong>{assessment.san && assessment.san + " · "}{assessment.message}</strong>
                {assessment.loss !== undefined && <p>Stockfish estimates a loss of {Math.round(assessment.loss * 100)} percentage points of expected score. Try the book move or continue your idea.</p>}
                {assessment.fen && <Link className="secondary" href={playLink(assessment.fen)}>Play this move out</Link>}
              </div>}
            </>}
          </div>
          <div className="action-row">
            {playable && <>
              {recall && !help && <button type="button" className="secondary" disabled={replying || checking} onClick={() => {
                setHelp("hint"); assisted.current.add(step.key);
              }}>Show hint</button>}
              <button className="secondary" type="button" disabled={replying || checking || help === "move"} onClick={() => {
                setHelp("move"); assisted.current.add(step.key);
              }}>Show move</button>
            </>}
            {finished && card && <button className="primary" type="button" onClick={() => onNext?.(Boolean(solved?.clean))}>Continue</button>}
            {finished && !card && <button className="primary" type="button" onClick={() => {
              const next = random ? "random" : "recall";
              onMode?.(next); restart(next);
            }}>{random ? "New opponent" : recall ? "Try again" : "Practice from memory"}</button>}
            {!card && <button className="text-button" type="button" onClick={() => restart()}>Restart line</button>}
          </div>
        </>}
        {played.length > 0 && <p className="opening-moves" aria-label="Moves played">
          {played.map(({ number, white, black }) => <span key={number}>{number}. {white}{black ? ` ${black}` : ""}</span>)}
        </p>}
        {!card && <div className="book-footer">
          <Link className="secondary" href={playLink(pos.fen)}>Play it out vs. Stockfish</Link>
          {!random && <label><input type="checkbox" checked={enabled} onChange={() => save({ key: trainingKey, choice: enabled ? "off" : "primary" })} /> Include this line in training</label>}
        </div>}
      </section>
    </div>
  </>;
}
