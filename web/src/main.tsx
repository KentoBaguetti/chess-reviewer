import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { api } from "./api";
import { PieceIcon } from "./components/PieceIcon";
import { Learning } from "./components/Learning";
import { PlayPage, PlaySetupPage } from "./components/Play";
import { Review } from "./components/Review";
import { Home } from "./components/Home";
import { Games } from "./components/Games";
import { GamePage } from "./components/Replay";
import { Progress } from "./components/Progress";
import { Settings } from "./components/Settings";
import { Link, useLocation } from "./navigation";
import { useResource } from "./resources";
import "./styles.css";

const pages = [
  { href: "/", name: "Home", icon: "M3 10L12 3L21 10V21H15V14H9V21H3Z" },
  { href: "/games", name: "Games", icon: "M3 3h18v18H3z M9 3v18 M15 3v18 M3 9h18 M3 15h18" },
  { href: "/learning", name: "Learning", icon: "M12 6Q7 3 2 5v14q5-2 10 1 5-3 10-1V5q-5-2-10 1v14" },
  { href: "/progress", name: "Progress", icon: "M3 3v18h18 M7 15l5-6 4 3 5-7" },
  { href: "/settings", name: "Settings", icon: "M3 7h4m6 0h8 M3 17h8m6 0h4 M7 7a3 3 0 1 0 6 0 3 3 0 1 0-6 0 M11 17a3 3 0 1 0 6 0 3 3 0 1 0-6 0" },
];

function routeId(match: RegExpMatchArray | null) {
  if (!match) return;
  try {
    return decodeURIComponent(match[1]);
  } catch {
    return undefined;
  }
}

function Appearance() {
  function change(value: string) {
    const root = document.documentElement;
    if (value === "system") delete root.dataset.theme;
    else root.dataset.theme = value;
    try {
      if (value === "system") localStorage.removeItem("chesslab.theme");
      else localStorage.setItem("chesslab.theme", value);
    } catch {
      // Keep the choice for the current page when storage is unavailable.
    }
  }

  return <label className="appearance">Theme
    <select defaultValue={document.documentElement.dataset.theme ?? "system"}
      onChange={(event) => change(event.target.value)}>
      <option value="system">System</option>
      <option value="light">Light</option>
      <option value="dark">Dark</option>
    </select>
  </label>;
}

function App() {
  const location = useLocation();
  const [path, query] = location.split("?");
  const status = useResource(api.status, "status");
  const reviewId = routeId(path.match(/^\/games\/([^/]+)\/review$/));
  const gameId = routeId(path.match(/^\/games\/([^/]+)$/));
  const playId = routeId(path.match(/^\/play\/([^/]+)$/));
  const section = path === "/practice" ? "learning" : path.split("/")[1];
  let page;
  if (reviewId) {
    page = <Review key={reviewId} gameId={reviewId} />;
  } else if (gameId) {
    page = <GamePage key={gameId} gameId={gameId} search={new URLSearchParams(query)} />;
  } else if (playId) {
    page = <PlayPage key={playId} gameId={playId} />;
  } else if (path === "/play") {
    page = <PlaySetupPage key={query} search={new URLSearchParams(query)} />;
  } else if (path === "/") {
    page = <Home />;
  } else if (path === "/games") {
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
        <Link className="brand" href="/"><span className="mark"><PieceIcon type="n" color="white" /></span>Chess Lab</Link>
        <nav aria-label="Main navigation">{pages.map(({ href, name, icon }) =>
          <Link key={href} href={href} aria-current={href === `/${section}` ? "page" : undefined}>
            <svg width="21" height="21" viewBox="0 0 24 24" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" fill="none" aria-hidden="true"><path d={icon} /></svg>
            {name}
          </Link>)}</nav>
        <Appearance />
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
