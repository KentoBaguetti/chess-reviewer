import { useEffect, useState } from "react";
import { initialFen, moveGroups, variationPositions } from "../chess";
import { Link, navigate } from "../navigation";
import { openings } from "../openings";
import type { Opening, OpeningLine } from "../openings";
import { Board } from "./Board";

const libraryPath = "/learning/openings";

function lessonHref(opening: Opening, line: OpeningLine) {
  return `${libraryPath}?${new URLSearchParams({ opening: opening.id, line: line.id })}`;
}

export function Openings({ search }: { search: URLSearchParams }) {
  const [recall, setRecall] = useState(false);
  const opening = openings.find(({ id }) => id === search.get("opening"));
  if (!opening) return <>
    <div className="page-heading"><h1>Openings</h1><p>Learn the plan, then play the line from memory.</p></div>
    <ul className="game-list opening-list">
      {openings.map((entry) => <li key={entry.id}>
        <Link href={lessonHref(entry, entry.lines[0])} className="game-row opening-row">
          <span className={`color-dot ${entry.color}`} aria-hidden="true" />
          <span className="game-row-title"><strong>{entry.name}</strong><small>{entry.description}</small></span>
          <span className="muted">{entry.color === "white" ? "Play White" : "Play Black"}</span>
          <span className="row-arrow" aria-hidden="true">›</span>
        </Link>
      </li>)}
    </ul>
  </>;

  const line = opening.lines.find(({ id }) => id === search.get("line")) ?? opening.lines[0];
  return <>
    <Link href={libraryPath} className="back-link"><span aria-hidden="true">‹</span> All openings</Link>
    <div className="page-heading"><h1>{opening.name}</h1><p>{opening.description}</p></div>
    <OpeningTrainer key={`${opening.id}/${line.id}`} opening={opening} line={line} recall={recall} setRecall={setRecall} />
  </>;
}

function OpeningTrainer({ opening, line, recall, setRecall }: {
  opening: Opening; line: OpeningLine; recall: boolean; setRecall: (value: boolean) => void;
}) {
  const firstPly = opening.color === "white" ? 0 : 1;
  const [ply, setPly] = useState(firstPly);
  const [help, setHelp] = useState<"hint" | "move">();
  const [offLine, setOffLine] = useState(false);
  const positions = variationPositions(initialFen, line.moves.map(([uci]) => uci));
  const finished = ply === line.moves.length;
  const replying = !finished && (ply - firstPly) % 2 !== 0;
  const turn = Math.floor((ply - firstPly) / 2);
  const [nextUci, nextSAN] = line.moves[ply] ?? [];
  const played = moveGroups(line.moves.slice(0, ply).map(([, san]) => san), initialFen);

  useEffect(() => {
    if (!replying) return;
    const reply = window.setTimeout(() => setPly((current) => current === ply ? current + 1 : current), 300);
    return () => window.clearTimeout(reply);
  }, [ply, replying]);

  function resetAssistance() {
    setHelp(undefined);
    setOffLine(false);
  }

  function restart() {
    setPly(firstPly);
    resetAssistance();
  }

  function play(uci: string) {
    if (finished || replying) return;
    if (uci !== nextUci) {
      setOffLine(true);
      return;
    }
    resetAssistance();
    setPly(ply + 1);
  }

  const player = opening.color === "white" ? "White" : "Black";
  return <>
    <div className="review-toolbar opening-toolbar">
      <label className="player-select">Variation
        <select value={line.id} onChange={(event) => {
          const selection = opening.lines.find(({ id }) => id === event.target.value);
          if (selection) navigate(lessonHref(opening, selection));
        }}>
          {opening.lines.map(({ id, name }) => <option key={id} value={id}>{name}</option>)}
        </select>
      </label>
      <div className="action-row" role="group" aria-label="Lesson mode">
        <button className="secondary toggle" type="button" aria-pressed={!recall} onClick={() => {
          if (recall) { setRecall(false); resetAssistance(); }
        }}>Learn</button>
        <button className="secondary toggle" type="button" aria-pressed={recall} onClick={() => {
          if (!recall) { setRecall(true); resetAssistance(); }
        }}>Recall</button>
      </div>
    </div>
    <div className="prompt-session">
      <div className="prompt-board">
        <header className="section-heading"><h2>Play {player}</h2>
          {!finished && <span>Your move {turn + 1} of {line.hints.length}</span>}
        </header>
        <Board fen={positions[ply]} orientation={opening.color} ply={ply} lastMove={line.moves[ply - 1]?.[0]}
          onMove={finished ? undefined : play} busy={replying} />
      </div>
      <section className="feedback-panel opening-guide" aria-label="Opening guide">
        <h2>{finished ? "Line complete" : recall ? "Recall the next move" : "Find the next move"}</h2>
        <div className="opening-instruction" role="status">
          {finished ? <p>{line.plan}</p> : replying ? <p>Playing the reply…</p> : <>
            {(!recall || help) && <p>{line.hints[turn]}</p>}
            {help === "move" && nextUci && <p><strong>{nextSAN}</strong> · {nextUci.slice(0, 2)} to {nextUci.slice(2, 4)}</p>}
            {offLine && <p>That move is outside this line. Try again.</p>}
          </>}
        </div>
        <div className="action-row">
          {!finished && <>
            {recall && !help && <button className="secondary" type="button" disabled={replying} onClick={() => setHelp("hint")}>Show hint</button>}
            <button className="secondary" type="button" disabled={replying || help === "move"} onClick={() => setHelp("move")}>Show move</button>
          </>}
          {finished && <button className="primary" type="button" onClick={() => {
            setRecall(true);
            restart();
          }}>{recall ? "Try again" : "Practice from memory"}</button>}
          {(!finished || !recall) && <button className="text-button" type="button" onClick={restart}>Restart line</button>}
        </div>
        {played.length > 0 && <p className="opening-moves" aria-label="Moves played">
          {played.map(({ number, white, black }) => <span key={number}>{number}. {white}{black ? ` ${black}` : ""}</span>)}
        </p>}
      </section>
    </div>
  </>;
}
