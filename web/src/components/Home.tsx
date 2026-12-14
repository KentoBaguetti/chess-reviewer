import { api } from "../api";
import { Link } from "../navigation";
import { useResource } from "../resources";
import { GameRow } from "./Games";
import { PieceIcon } from "./PieceIcon";
import { LoadState } from "./States";
import "./Home.css";

export function Home() {
  const library = useResource((signal) => api.games(0, signal), "library");
  return <div className="home">
    <div className="page-heading"><h1>Today</h1></div>
    <LoadState resource={library}>{({ total, items }) => total ? <>
      <Training />
      <section>
        <header className="section-heading"><h2>Recent games</h2><Link href="/games">All games</Link></header>
        <ul className="game-list">{items.slice(0, 3).map(game => <GameRow key={game.id} game={game} />)}</ul>
      </section>
    </> : <NextStep title="Start with a game" detail="Enter your Chess.com username or paste a PGN to find positions worth practicing."
      href="/games" action="Import a game" />}</LoadState>
  </div>;
}

function NextStep({ title, detail, href, action }: { title: string; detail: string; href: string; action: string }) {
  return <section className="next-step">
    <div><h2>{title}</h2><p>{detail}</p><Link className="primary" href={href}>{action}</Link></div>
    <div className="home-knight"><PieceIcon type="n" color="white" /></div>
  </section>;
}

function Training() {
  const due = useResource(api.due, "due");
  const training = useResource(api.practiceSet, "training");
  const reviews = useResource((signal) => api.games(0, signal, "reviewStatus=in_progress"), "unfinished");
  const daily = training.value?.daily;
  const remaining = daily?.items.length ?? 0;
  const focus = training.value?.profile?.rows.find(row => row.games >= 2);
  return <>
    <LoadState resource={due}>{({ items }) => items.length ?
      <NextStep title={items.length === 1 ? "1 exercise due" : items.length + " exercises due"}
        detail={remaining ? "Start with scheduled reviews, then continue today’s plan." : "Try your saved positions from memory."}
        href="/learning" action="Review due exercises" /> :
      <LoadState resource={training}>{set => daily && remaining ?
        <NextStep title="Today’s practice" detail={daily.completed + " of " + (daily.completed + remaining) + " positions complete"}
          href="/learning" action="Open daily plan" /> :
        set.items.length ? <NextStep title={daily?.completed ? "Daily practice complete" : "No exercises due"}
          detail="Revisit a turning point from a recent game." href="/learning" action="Extra practice" /> :
        <NextStep title="Build your practice plan" detail="Analyze a game to find turning points and save exercises."
          href="/games" action="Choose a game" />}</LoadState>
    }</LoadState>
    <div className="home-columns">
      <section>
        <header className="section-heading"><h2>Unfinished reviews</h2></header>
        <LoadState resource={reviews}>{({ items }) => {
          const open = items.filter(game => game.reviewStatus === "in_progress");
          return open.length ? <ul className="game-list">{open.slice(0, 3).map(game =>
            <GameRow game={game} key={game.id} resume />)}</ul> : <p className="muted">No reviews in progress.</p>;
        }}</LoadState>
      </section>
      <section>
        <header className="section-heading"><h2>Recurring weakness</h2><Link href="/progress">Progress</Link></header>
        <LoadState resource={training}>{({ profile }) => focus ?
          <><p><strong>{focus.theme}</strong> in {focus.games} of your last {profile?.games} analyzed games.</p>
            <div className="action-row">{focus.examples.slice(0, 3).map(example =>
              <Link key={example.gameId + "/" + example.ply} href={`/games/${encodeURIComponent(example.gameId)}?ply=${example.ply}`}>
                {example.severity} · Move {Math.floor(example.ply / 2) + 1}
              </Link>)}</div></> :
          <p className="muted">A theme appears here once it comes up in two analyzed games.</p>}</LoadState>
      </section>
    </div>
  </>;
}
