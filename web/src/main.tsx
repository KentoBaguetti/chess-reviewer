import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { api } from "./api";
import { Learning } from "./components/Learning";
import { PlayPage, PlaySetupPage } from "./components/Play";
import { Review } from "./components/Review";
import { Games } from "./components/Games";
import { GamePage } from "./components/Replay";
import { Progress } from "./components/Progress";
import { Settings } from "./components/Settings";
import { Link, useLocation } from "./navigation";
import { useResource } from "./resources";
import "./styles.css";

const pages = [
  { href: "/games", name: "Games" },
  { href: "/learning", name: "Learning" },
  { href: "/progress", name: "Progress" },
  { href: "/settings", name: "Settings" },
];

function routeId(match: RegExpMatchArray | null) {
  if (!match) return;
  try {
    return decodeURIComponent(match[1]);
  } catch {
    return undefined;
  }
}

function App() {
  const location = useLocation();
  const [path, query] = location.split("?");
  const status = useResource(api.status, "status");
  const reviewId = routeId(path.match(/^\/games\/([^/]+)\/review$/));
  const gameId = routeId(path.match(/^\/games\/([^/]+)$/));
  const playId = routeId(path.match(/^\/play\/([^/]+)$/));
  const section = path === "/practice" ? "learning" : path.split("/")[1] || "games";
  let page;
  if (reviewId) {
    page = <Review key={reviewId} gameId={reviewId} />;
  } else if (gameId) {
    page = <GamePage key={gameId} gameId={gameId} search={new URLSearchParams(query)} />;
  } else if (playId) {
    page = <PlayPage key={playId} gameId={playId} />;
  } else if (path === "/play") {
    page = <PlaySetupPage key={query} search={new URLSearchParams(query)} />;
  } else if (path === "/" || path === "/games") {
    page = <Games />;
  } else if (path === "/practice" || path === "/learning" || path === "/learning/openings") {
    page = <Learning openingsQuery={path === "/learning/openings" ? query ?? "" : undefined} />;
  } else if (path === "/progress") {
    page = <Progress />;
  } else if (path === "/settings") {
    page = <Settings status={status} />;
  } else {
    page = <><div className="page-heading"><h1>Page unavailable</h1></div><Link href="/games" className="text-button">Go to games</Link></>;
  }

  return <>
    <a className="skip-link" href="#main">Skip to content</a>
    <header className="site-header">
      <div className="header-inner">
        <Link className="brand" href="/games"><span className="mark" aria-hidden="true">♞</span>Chess Lab</Link>
        <nav aria-label="Main navigation">{pages.map(({ href, name }) =>
          <Link key={href} href={href} aria-current={href === `/${section}` ? "page" : undefined}>{name}</Link>)}</nav>
        <div className="connection" title="Chess Lab service">
          <span className={`connection-dot ${status.value ? "online" : ""}`} aria-hidden="true" />
          {status.value?.version === "fixtures" ? "Fixture mode" : status.value ? "Local service" : status.loading ? "Connecting" : "Service offline"}
          {status.error !== undefined && <button className="text-button" type="button" onClick={status.reload}>Retry</button>}
        </div>
      </div>
    </header>
    <main className="main" id="main">{page}</main>
  </>;
}

createRoot(document.getElementById("root")!).render(<StrictMode><App /></StrictMode>);
