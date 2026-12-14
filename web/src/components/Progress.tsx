import { lazy, Suspense, useState } from "react";
import { api } from "../api";
import type { RatingPoint, RapidProgress, RapidWindow, ThemeCount, WeaknessExample, WeaknessProfile } from "../models";
import { Link } from "../navigation";
import { useResource } from "../resources";
import { RapidPilot, readPilot } from "./RapidPilot";
import { EmptyState, LoadState } from "./States";

const RatingPlot = lazy(() => import("./RatingPlot"));
const dateFormat = new Intl.DateTimeFormat(undefined, { dateStyle: "medium" });

export function Progress() {
  const training = useResource(api.practiceSet, "weaknesses");
  const [focus, setFocus] = useState(readPilot);
  const anchor = focus?.games[0];
  const progress = useResource(signal => api.progress(signal, anchor), anchor ?? "");
  return <>
    <div className="page-heading"><h1>Progress</h1></div>
    <LoadState resource={progress}>{report => <>
      <RapidPilot report={report} focus={focus} onChange={setFocus} />
      <RapidReport report={report} />
    </>}</LoadState>
    <LoadState resource={training}>{({ profile }) => profile ? <Weaknesses profile={profile} /> : null}</LoadState>
  </>;
}

function Examples({ examples }: { examples: WeaknessExample[] }) {
  return <ul>{examples.map((example) => <li key={example.gameId + "/" + example.ply}>
              <Link href={`/games/${encodeURIComponent(example.gameId)}?ply=${example.ply}`}>
                {example.severity}{example.miss && " · Miss"} · Move {Math.floor(example.ply / 2) + 1}
              </Link>
            </li>)}</ul>;
}

function Trend({ row, profile }: { row: WeaknessProfile["rows"][number]; profile: WeaknessProfile }) {
  if (!profile.previous || !profile.games) return <span className="muted">No baseline</span>;
  const previous = row.previous / profile.previous;
  const current = row.games / profile.games;
  const change = Math.round(1000 * (current - previous)) / 10;
  return <div className="trend">
    <span className="trend-bars" aria-hidden="true">
      <i style={{ width: previous * 100 + "%" }} /><i style={{ width: current * 100 + "%" }} />
    </span>
    <strong aria-label={change === 0 ? "Stable" : `${Math.abs(change)} percentage points ${change > 0 ? "higher" : "lower"}`}>{change === 0 ? "Stable" : `${change > 0 ? "↑" : "↓"} ${Math.abs(change)} pp`}</strong>
  </div>;
}

function Weaknesses({ profile }: { profile: WeaknessProfile }) {
  const [sort, setSort] = useState("priority");
  const rows = [...profile.rows];
  if (sort === "misses") rows.sort((a, b) => b.misses - a.misses);
  if (sort === "blunders") rows.sort((a, b) => b.blunders - a.blunders);
  return <section className="report-section weakness-profile">
    <header className="section-heading"><h2>Weakness profile</h2><Link href="/learning">Daily practice</Link></header>
    <p>Last {profile.games} analyzed games · All time controls</p>
    {profile.rows.length ? <>
      <label className="player-select">Sort themes
        <select value={sort} onChange={(event) => setSort(event.target.value)}>
          <option value="priority">Training priority</option>
          <option value="misses">Most misses</option>
          <option value="blunders">Most blunders</option>
        </select>
      </label>
      <div className="theme-report">
        {rows.map((row) => <article key={row.theme} className="theme-row">
          <div className="theme-name">{row.examples.length ? <details>
            <summary>{row.theme}</summary><Examples examples={row.examples} />
          </details> : <strong>{row.theme}</strong>}</div>
          <Trend row={row} profile={profile} />
          <dl>
            <div><dt>Previous</dt><dd>{profile.previous ? `${row.previous} / ${profile.previous}` : "—"}</dd></div>
            <div><dt>Recent</dt><dd>{row.games} / {profile.games}</dd></div>
            <div><dt>Misses</dt><dd>{row.misses}</dd></div>
            <div><dt>Blunders</dt><dd>{row.blunders}</dd></div>
            <div><dt>First try</dt><dd>{row.attempts ? `${row.correct} / ${row.attempts}` : "—"}</dd></div>
          </dl>
        </article>)}
      </div>
      <p className="muted">Bars compare the share of games affected. Previous is on top, recent below. A down arrow means a smaller share.</p>
      <details className="ratings-data">
        <summary>How to read your results</summary>
        <p className="muted">Changes are in percentage points (pp). Expand a theme to replay its positions.</p>
        <p className="muted">Training priority considers how recently and often a theme appeared, how much expected score you lost and your first attempts in scheduled reviews.</p>
        <p className="muted">Each game contributes up to five turning points. A miss can also be a blunder. Saved themes override automatic labels.</p>
      </details>
    </> : <p>No themes yet. Analyze games or label a turning point in review.</p>}
    {Boolean(profile.unclassified?.length) && <details className="ratings-data">
      <summary>Unclassified positions ({profile.unknown})</summary><Examples examples={profile.unclassified!} />
    </details>}
    {!profile.unclassified?.length && profile.unknown > 0 && <p className="muted">{profile.unknown} unclassified</p>}
  </section>;
}

function RapidReport({ report }: { report: RapidProgress }) {
  const { recent, previous, ratings, firstTry } = report;
  const themes = [...new Set([...recent.themes, ...previous.themes].map(({ theme }) => theme))].sort();
  const ratingByGame = new Map(ratings.map((point) => [point.gameId, point]));
  return <div className="progress-layout">
    <header className="section-heading"><h2>Rated Chess.com Rapid</h2>
      <span>First-try practice across all games · {firstTry.total ? `${firstTry.correct} / ${firstTry.total}` : "No attempts yet"}</span>
    </header>
    {Boolean(report.excludedMetadataCount) && <p className="notice">
      {report.excludedMetadataCount} Chess.com {report.excludedMetadataCount === 1 ? "game was" : "games were"} left out because date, time control, or rated status was unavailable.
    </p>}
    <section aria-labelledby="ratings-heading" className="report-section">
      <header className="section-heading"><h2 id="ratings-heading">Rapid rating</h2></header>
      {!ratings.length ? <EmptyState title="No recorded ratings">
        <p>Import rated Chess.com Rapid games to see your rating history.</p>
      </EmptyState> : <>
        <RatingChart points={ratings} />
        <details className="ratings-data">
          <summary>Rating history</summary>
          <table className="report-table">
            <thead><tr><th>Date</th><th>Rating</th></tr></thead>
            <tbody>{[...ratings].reverse().map(({ gameId, playedAt, rating }) =>
              <tr key={gameId}><td><Link href={`/games/${encodeURIComponent(gameId)}`}>{dateFormat.format(new Date(playedAt))}</Link></td><td>{rating}</td></tr>)}</tbody>
          </table>
        </details>
      </>}
    </section>
    <section aria-labelledby="themes-heading" className="report-section">
      <header className="section-heading"><h2 id="themes-heading">Recurring themes · Rolling groups</h2></header>
      <div className="report-windows">
        <WindowCoverage label="Recent" value={recent} />
        <WindowCoverage label="Previous" value={previous} />
      </div>
      {themes.length ? <table className="report-table">
        <thead><tr><th>Confirmed theme</th><th>Recent</th><th>Previous</th></tr></thead>
        <tbody>{themes.map((theme) => <tr key={theme}>
          <th scope="row">{theme}</th>
          {[recent, previous].map((window, index) =>
            <td key={index}><ThemeGames count={window.themes.find((item) => item.theme === theme)}
              reviewed={window.reviewedCount} ratingByGame={ratingByGame} /></td>)}
        </tr>)}</tbody>
      </table> : <p className="muted">Confirmed themes from completed reviews will appear here.</p>}
    </section>
  </div>;
}

function WindowCoverage({ label, value }: { label: string; value: RapidWindow }) {
  return <p><strong>{label} window</strong>
    <span>{value.gameCount} of 10 games · {value.reviewedCount} reviewed{value.gameCount < 10 ? " · Incomplete" : ""}</span>
    {value.missingRatingCount > 0 && <span>{value.missingRatingCount} without a rating</span>}
  </p>;
}

function ThemeGames({ count, reviewed, ratingByGame }: {
  count?: ThemeCount; reviewed: number; ratingByGame: Map<string, RatingPoint>;
}) {
  if (!reviewed) return <>Unavailable</>;
  if (!count?.gameCount) return <>0 / {reviewed}</>;
  return <details>
    <summary>{count.gameCount} / {reviewed}</summary>
    <ul>{count.gameIds.map((gameId, index) => {
      const game = ratingByGame.get(gameId);
      return <li key={gameId}><Link href={`/games/${encodeURIComponent(gameId)}`}>
        {game ? dateFormat.format(new Date(game.playedAt)) : `Open game ${index + 1}`}
      </Link></li>;
    })}</ul>
  </details>;
}

function RatingChart({ points }: { points: RatingPoint[] }) {
  const ordered = [...points].sort((a, b) => Date.parse(a.playedAt) - Date.parse(b.playedAt));
  const first = ordered[0];
  const last = ordered.at(-1)!;
  const change = last.rating - first.rating;

  return <div className="rating-chart">
    <p className="rating-summary">
      <strong>{last.rating}</strong> Latest rating
      {ordered.length > 1 && <span>{change > 0 ? "+" : ""}{change} since {dateFormat.format(new Date(first.playedAt))}</span>}
    </p>
    {ordered.length > 1 && <>
      <div className="rating-plot">
        <Suspense fallback={null}><RatingPlot points={ordered} /></Suspense>
      </div>
      <div className="rating-chart-dates"><span>{dateFormat.format(new Date(first.playedAt))}</span>
        <span>{dateFormat.format(new Date(last.playedAt))}</span></div>
    </>}
  </div>;
}
