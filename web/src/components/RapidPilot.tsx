import { useState } from "react";
import type { RapidProgress, RapidWindow } from "../models";
import { Link } from "../navigation";
import "./RapidPilot.css";

const key = "chesslab.rapidPilot";
type Focus = { theme: string; games: string[] };

export function readPilot(): Focus | null {
  try {
    const value = JSON.parse(localStorage.getItem(key) ?? "null");
    if (typeof value?.theme === "string" && Array.isArray(value.games) && value.games.length === 10 &&
      value.games.every((id: unknown) => typeof id === "string" && id)) return value;
  } catch { /* Storage may be disabled. */ }
  return null;
}

function occurrences(group: RapidWindow, theme?: string) {
  return group.themes.find(item => item.theme === theme)?.gameCount ?? 0;
}

function outcome(baseline: RapidWindow, followUp: RapidWindow, theme: string) {
  const change = occurrences(followUp, theme) - occurrences(baseline, theme);
  if (!change) return "The theme appeared equally often in both groups.";
  return `The theme appeared in ${Math.abs(change)} ${change < 0 ? "fewer" : "more"} ${Math.abs(change) === 1 ? "game" : "games"} in the second group.`;
}

function Coverage({ group, label, theme }: { group: RapidWindow; label: string; theme?: string }) {
  const confirmed = occurrences(group, theme);
  return <div>
    <strong>{label}</strong>
    <progress aria-label={label + " reviews"} value={group.reviewedCount} max={10} />
    <p>{group.reviewedCount} of 10 reviewed · {group.gameCount} imported</p>
    {theme && <p>{group.reviewedCount ? `Confirmed in ${confirmed} of ${group.reviewedCount} reviewed games` : "Awaiting reviews"}</p>}
  </div>;
}

export function RapidPilot({ report, focus, onChange }: {
  report: RapidProgress; focus: Focus | null; onChange: (next: Focus | null) => void;
}) {
  const [error, setError] = useState(false);
  const { recent, pilot } = report;
  const choices = recent.themes.filter(item => item.gameCount >= 2);
  function save(next: Focus | null) {
    try {
      if (next) localStorage.setItem(key, JSON.stringify(next));
      else localStorage.removeItem(key);
      onChange(next);
    } catch { setError(true); }
  }
  const matches = pilot && JSON.stringify(pilot.baseline.gameIds) === JSON.stringify(focus?.games);
  return <section className="rapid-pilot" aria-label="Rapid pilot">
    <h2>Two-week Rapid pilot</h2>
    {focus ? <>
      <p>Rated Chess.com Rapid · <strong>{focus.theme}</strong></p>
      {matches ? <>
        <div className="pilot-groups">
          <Coverage group={pilot.baseline} label="Baseline" theme={focus.theme} />
          <Coverage group={pilot.followUp} label="Next 10" theme={focus.theme} />
        </div>
        {pilot.baseline.reviewedCount === 10 && pilot.followUp.reviewedCount === 10 ?
          <p>{outcome(pilot.baseline, pilot.followUp, focus.theme)}</p> :
          <p>Finish both groups before comparing results. <Link href="/games">Review games</Link></p>}
      </> : <p>The saved baseline no longer matches your imported games. Check your library or reset the pilot.</p>}
      <details><summary>Reset pilot</summary>
        <p>This clears the focus and baseline in this browser. Your reviews stay saved.</p>
        <button className="secondary" onClick={() => save(null)}>Clear focus and baseline</button>
      </details>
    </> : <>
      <p>Review your latest 10 rated Chess.com Rapid games. Pick a recurring theme to track over the next 10.</p>
      <Coverage group={recent} label="Baseline" />
      {recent.reviewedCount < 10 ? <Link className="primary" href="/games">Import or review games</Link> :
        choices.length ? <>
          <p>Choose a focus to save this baseline in this browser.</p>
          <div className="action-row">{choices.map(item => <button key={item.theme} className="secondary"
            onClick={() => save({ theme: item.theme, games: recent.gameIds })}>
            {item.theme} · {item.gameCount} of 10
          </button>)}</div>
        </> : <p>No theme was confirmed in at least two games. <Link href="/games">Check review labels</Link></p>}
    </>}
    {error && <p role="alert">Allow browser storage to save changes to your pilot.</p>}
  </section>;
}
