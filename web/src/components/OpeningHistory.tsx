import { Link } from "../navigation";
import type { Match, Repair } from "../repertoire";

function gameCount(count: number) {
  return `${count} ${count === 1 ? "game" : "games"}`;
}

function moveLabel(uci: string) {
  return `${uci.slice(0, 2)}–${uci.slice(2, 4)}${uci[4] ? "=" + uci[4].toUpperCase() : ""}`;
}

function GameLink({ game, ply }: { game: Match["game"]; ply: number }) {
  return <Link href={`/games/${encodeURIComponent(game.id)}?ply=${ply}`}>
    {game.white} vs. {game.black}{game.playedAt && ` · ${game.playedAt.slice(0, 10)}`}
  </Link>;
}

function OpeningResults({ games }: { games: Match[] }) {
  const { opening } = games[0].book;
  const departures = games.filter(({ repair }) => repair).length;
  const replies = new Map<string, number>();
  for (const { repair, game } of games) {
    const reply = repair && game.moves[repair.ply - 1]?.uci;
    if (reply) replies.set(reply, (replies.get(reply) ?? 0) + 1);
  }
  const repeated = [...replies].filter(([, count]) => count > 1).sort((a, b) => b[1] - a[1]);
  return <details className="ratings-data">
    <summary><strong>{opening.name}</strong> · {gameCount(games.length)} · {departures} {departures === 1 ? "deviation" : "deviations"}</summary>
    {repeated.length > 0 && <p className="muted">Repeated replies before your deviations · {repeated.map(([move, count]) =>
      `${moveLabel(move)} (${gameCount(count)})`).join(", ")}</p>}
    <ul>
      {games.map(({ game, depth, score, repair, opponentMove }) => <li key={game.id}>
        <div className="game-row-title">
          <GameLink game={game} ply={depth} />
          <small>
            {game.result} · In book after move {Math.ceil(depth / 2)}{depth % 2 ? " (White)" : " (Black)"}
            {score !== null && ` · Your expected score ${Math.round(score * 100)}%`}
          </small>
          {opponentMove && <small>Opponent went outside the repertoire with {moveLabel(opponentMove)}.</small>}
          {repair && <small>Your first deviation was {moveLabel(game.moves[repair.ply].uci)} on move {Math.floor(repair.ply / 2) + 1}.</small>}
        </div>
      </li>)}
    </ul>
  </details>;
}

function scoreChange(loss: number | null) {
  if (loss === null) return "No evaluation";
  if (loss === 0) return "No drop in expected score";
  const points = Math.round(loss * 100);
  return `Expected score fell by ${points || "less than 1"} percentage ${points > 1 ? "points" : "point"}`;
}

function RepairList({ groups, onRepair }: { groups: Repair[][]; onRepair: (repair: Repair) => void }) {
  return <ul>{groups.map((group) => {
    const first = group[0];
    const { game, ply, step } = first;
    const reply = game.moves[ply - 1];
    const label = `${step.opening.name} · Move ${Math.floor(ply / 2) + 1}`;
    return <li key={step.key}>
      <div className="game-row-title">
        <strong>{label}{reply && ` after ${moveLabel(reply.uci)}`}</strong>
        <small>{gameCount(group.length)} · You played {moveLabel(game.moves[ply].uci)} · {scoreChange(first.loss)}</small>
        <GameLink game={game} ply={ply} />
      </div>
      <button type="button" className="secondary" aria-label={`Practice position · ${label} from ${game.white} vs. ${game.black}`}
        onClick={() => onRepair(first)}>Practice position</button>
    </li>;
  })}</ul>;
}

export function OpeningHistory({ matches, repairs, onRepair }: {
  matches: Match[];
  repairs: Repair[][];
  onRepair: (repair: Repair) => void;
}) {
  const byOpening = new Map<string, Match[]>();
  for (const match of matches) {
    const id = match.book.opening.id;
    const group = byOpening.get(id);
    if (group) group.push(match);
    else byOpening.set(id, [match]);
  }
  const groups = [...byOpening.values()].sort((a, b) => b.length - a.length);

  return <section className="saved-practice" aria-labelledby="opening-history">
    <header className="section-heading">
      <h2 id="opening-history">From your games</h2>
      <span>{gameCount(matches.length)} matched</span>
    </header>
    {!matches.length ? <p className="muted">No recent games matched your selected lines. Try adding more lines or importing more <Link href="/games">games</Link>.</p> : <>
      <p className="muted">Expand an opening to see your games and your opponents’ replies. A deviation means you played a move outside your selected lines. It can still be a good move.</p>
      {groups.map((games) => <OpeningResults key={games[0].book.opening.id} games={games} />)}
      {repairs.length > 0 && <>
        <div className="section-heading"><strong>Positions to revisit</strong></div>
        <p className="muted">Your first deviation in each game, grouped by position. Each example shows the latest game in that group.</p>
        <RepairList groups={repairs.slice(0, 3)} onRepair={onRepair} />
        {repairs.length > 3 && <details className="ratings-data">
          <summary>Show {repairs.length - 3} more {repairs.length === 4 ? "position" : "positions"}</summary>
          <RepairList groups={repairs.slice(3)} onRepair={onRepair} />
        </details>}
      </>}
    </>}
  </section>;
}
