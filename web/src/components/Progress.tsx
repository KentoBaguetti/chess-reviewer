import { useEffect, useRef } from "react";
import { api } from "../api";
import type { RatingPoint, RapidProgress, RapidWindow, ThemeCount } from "../models";
import { Link } from "../navigation";
import { useResource } from "../resources";
import { EmptyState, LoadState } from "./States";

const dateFormat = new Intl.DateTimeFormat(undefined, { dateStyle: "medium" });

export function Progress() {
  const progress = useResource(api.progress, "rapid");
  return <>
    <div className="page-heading"><h1>Progress</h1><p>Rated Chess.com Rapid</p></div>
    <LoadState resource={progress}>{(report) => <RapidReport report={report} />}</LoadState>
  </>;
}

function RapidReport({ report }: { report: RapidProgress }) {
  const { recent, previous, ratings, firstTry } = report;
  const themes = [...new Set([...recent.themes, ...previous.themes].map(({ theme }) => theme))].sort();
  const ratingByGame = new Map(ratings.map((point) => [point.gameId, point]));
  return <div className="progress-layout">
    <section className="report-cover">
      <div><span>Recent reviews</span><strong>{recent.reviewedCount} / {recent.gameCount}</strong></div>
      <div><span>Previous reviews</span><strong>{previous.reviewedCount} / {previous.gameCount}</strong></div>
      <div><span>First-try practice</span><strong>{firstTry.total ? `${firstTry.correct} / ${firstTry.total}` : "Unavailable"}</strong></div>
    </section>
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
      <header className="section-heading"><h2 id="themes-heading">Recurring themes</h2></header>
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
    <span>{value.gameCount} of 10 games{value.gameCount < 10 ? " · Incomplete" : ""}</span>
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
  const canvas = useRef<HTMLCanvasElement>(null);
  const ordered = [...points].sort((a, b) => a.playedAt.localeCompare(b.playedAt));
  const first = ordered[0];
  const last = ordered.at(-1)!;

  useEffect(() => {
    const element = canvas.current;
    const context = element?.getContext("2d");
    if (!element || !context) return;
    const start = new Date(first.playedAt).getTime();
    const span = new Date(last.playedAt).getTime() - start;
    const minimum = Math.min(...ordered.map((point) => point.rating));
    const maximum = Math.max(...ordered.map((point) => point.rating));
    const range = Math.max(20, maximum - minimum);
    const draw = () => {
      const { width, height } = element.getBoundingClientRect();
      const density = window.devicePixelRatio || 1;
      element.width = width * density;
      element.height = height * density;
      context.setTransform(density, 0, 0, density, 0, 0);
      const pad = 12;
      const coordinates = ordered.map(({ playedAt, rating }, i) => {
        const fraction = span > 0 ? (new Date(playedAt).getTime() - start) / span : i / (ordered.length - 1);
        return [pad + (width - pad * 2) * fraction, height - pad - (height - pad * 2) * (rating - minimum) / range];
      });
      context.strokeStyle = "#c0c9d0";
      for (const fraction of [0.25, .5, .75]) {
        context.beginPath();
        context.moveTo(pad, height * fraction);
        context.lineTo(width - pad, height * fraction);
        context.stroke();
      }
      context.strokeStyle = context.fillStyle = "#254e68";
      context.lineWidth = 2;
      context.beginPath();
      for (const [i, [x, y]] of coordinates.entries()) {
        if (i === 0) context.moveTo(x, y);
        else context.lineTo(x, y);
      }
      context.stroke();
      for (const [x, y] of coordinates) {
        context.beginPath();
        context.arc(x, y, 3.5, 0, Math.PI * 2);
        context.fill();
      }
    };
    const observer = new ResizeObserver(draw);
    observer.observe(element);
    return () => observer.disconnect();
  }, [points]);

  return <div className="rating-chart">
    <p><strong>{last.rating}</strong> <span className="muted">Latest rating</span></p>
    {ordered.length > 1 && <>
      <canvas ref={canvas} aria-label={`Rapid rating from ${first.rating} to ${last.rating}`} role="img" />
      <div className="rating-chart-dates"><span>{dateFormat.format(new Date(first.playedAt))}</span>
        <span>{dateFormat.format(new Date(last.playedAt))}</span></div>
    </>}
  </div>;
}
