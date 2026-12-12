import { useEffect, useMemo, useRef, useState } from "react";
import { api } from "../api";
import type { OpeningProgress, OpeningUpdate } from "../models";
import { Link, navigate } from "../navigation";
import { books, cardsFor, dailyPlan, lineKey, mastery, matchGame, repairsFor } from "../repertoire";
import type { Book, Branch, Repair } from "../repertoire";
import { useResource } from "../resources";
import { ErrorNotice, Loading } from "./States";
import { OpeningHistory } from "./OpeningHistory";
import { OpeningLesson, type Mode } from "./OpeningLesson";
import "./Openings.css";

const base = "/learning/openings";
const empty: OpeningProgress = { today: "", choices: {}, cards: {} };
type Task = { step: Branch; repair?: Repair };
type Session = { title: string; items: Task[]; retry: Task[]; index: number; correct: number };

// Keep writes ordered even if the player moves through a line quickly.
function useStudy() {
  const [profile, setProfile] = useState<OpeningProgress>();
  const [error, setError] = useState<unknown>();
  const [saving, setSaving] = useState(false);
  const queue = useRef<OpeningUpdate[]>([]);
  const running = useRef(false);
  async function sync(update?: OpeningUpdate) {
    if (update) queue.current.push(update);
    if (running.current) return;
    running.current = true;
    setSaving(true);
    setError(undefined);
    try {
      if (!queue.current.length) setProfile(await api.openingProgress());
      while (queue.current.length) {
        setProfile(await api.recordOpening(queue.current[0]));
        queue.current.shift();
      }
    } catch (problem) {
      setError(problem);
    } finally {
      running.current = false;
      setSaving(false);
    }
  }
  useEffect(() => {
    const refresh = () => { void sync(); };
    refresh();
    window.addEventListener("focus", refresh);
    return () => window.removeEventListener("focus", refresh);
  }, []);
  return { profile, error, saving, sync };
}

export function Openings({ search }: { search: URLSearchParams }) {
  const study = useStudy();
  const profile = study.profile ?? empty;
  const history = useResource(api.openingGames, "openings");
  const [mode, setMode] = useState<Mode>("learn");
  const [session, setSession] = useState<Session>();
  const book = books.find(({ opening }) => opening.id === search.get("opening"));
  const matches = useMemo(() => (history.value?.items ?? []).flatMap((game) =>
    matchGame(game, profile) ?? []), [history.value, profile]);
  const repairs = repairsFor(matches);
  const plan = dailyPlan(profile, repairs);
  const begin = (title: string, items: Session["items"]) => {
    setSession({ title, items, retry: [], index: 0, correct: 0 });
    window.scrollTo(0, 0);
  };
  const save = (update: OpeningUpdate) => { void study.sync(update); };
  const status = study.error !== undefined ? <div role="alert" className="notice notice-error">
    <p>Opening progress hasn’t synced. Retry before leaving this page.</p>
    <button type="button" className="text-button" onClick={() => void study.sync()}>Retry sync</button>
  </div> : null;

  if (session && !book) {
    const current = session.items[session.index];
    return <>
      <button className="back-link" type="button" onClick={() => setSession(undefined)}>‹ Back to openings</button>
      {status}
      <div className="page-heading"><h1>{session.title}</h1>
        {current && <p>Position {session.index + 1} of {session.items.length} · {current.step.opening.name}</p>}
      </div>
      {current ? <OpeningLesson key={session.index}
        book={books.find((b) => b.opening.id === current.step.opening.id)!}
        lineId={current.step.line.id} mode="recall" profile={profile} save={save}
        card={current.step} repair={current.repair}
        onNext={(correct) => {
          setSession({ ...session, retry: correct ? session.retry : [...session.retry, current], index: session.index + 1, correct: session.correct + Number(correct) });
          window.scrollTo(0, 0);
        }} /> : <section className="session-summary">
          <h2>Session complete</h2>
          <p>{session.correct} of {session.items.length} recalled without help.</p>
          {session.retry.length > 0 && <button type="button" className="secondary"
            onClick={() => begin("Retry missed positions", session.retry)}>Retry missed positions ({session.retry.length})</button>}
          <button type="button" className="primary" onClick={() => setSession(undefined)}>Return to openings</button>
        </section>}
    </>;
  }

  if (book) {
    const line = book.routes.find((r) => r.line.id === search.get("line")) ?? book.routes[0];
    return <>
      <Link href={base} className="back-link" onClick={() => { setSession(undefined); setMode("learn"); }}><span aria-hidden="true">‹</span> All openings</Link>
      {status}
      <div className="page-heading"><h1>{book.opening.name}</h1><p>{book.opening.description}</p></div>
      <OpeningLesson key={book.opening.id + line.line.id} book={book} lineId={line.line.id}
        mode={mode} onMode={setMode} profile={profile} save={save}
        onLine={(id) => navigate(lessonUrl(book, id))} />
    </>;
  }

  return <div className="opening-home">
    <div className="page-heading"><h1>Openings</h1></div>
    {status}
    <section className="daily-plan">
      <header className="section-heading"><h2>Today’s opening practice</h2>
        {study.profile && <span>{plan.completed} reviewed today</span>}
      </header>
      {!study.profile && !study.error ? <Loading /> : plan.items.length ? <>
        <p>{plan.items.length} positions · Review due moves first, then try positions from your games and new lines.</p>
        <button type="button" className="primary" disabled={study.saving || !study.profile}
          onClick={() => begin("Opening practice", plan.items.map((step) => ({ step, repair: repairs.find(([r]) => r.step.key === step.key)?.[0] })))}>Start training</button>
      </> : <p>{plan.completed ? "You’re done for today. Keep exploring below." : "No positions due. Choose a line below to study."}</p>}
    </section>
    <header className="section-heading"><h2>My repertoire</h2>
      <span>{books.reduce((sum, b) => sum + b.routes.length, 0)} variations</span>
    </header>
    {books.map((b) => <RepertoireRow key={b.opening.id} book={b} profile={profile} save={save} />)}
    <details className="ratings-data">
      <summary>How mastery and reviews work</summary>
      <p>Recall a position unaided on separate review days to advance through 3, 7, 14 and 30 days. Hints bring it back tomorrow. Misses stay due until you retry. Learn and Explore are for study.</p>
      <p>Mastery averages these four steps across enabled positions, with half credit for overdue positions. Daily training takes up to 12 positions and prioritizes primary openings. Paused openings remain available for study.</p>
    </details>
    {history.loading ? <Loading text="Checking your games…" /> : history.error !== undefined ?
      <ErrorNotice error={history.error} retry={history.reload} /> : <>
      {repairs.length > 0 && <button className="secondary" type="button"
        onClick={() => begin("Repair my openings", repairs.slice(0,12).map(([repair]) => ({ step: repair.step, repair })))}>
        Practice {Math.min(repairs.length,12)} game {repairs.length === 1 ? "position" : "positions"}
      </button>}
      <OpeningHistory matches={matches} repairs={repairs} onRepair={(repair) => begin("Repair my openings", [{ step: repair.step, repair }])} />
    </>}
  </div>;
}

function lessonUrl(book: Book, id: string) {
  return base + "?" + new URLSearchParams({ opening: book.opening.id, line: id });
}

function RepertoireRow({ book, profile, save }: { book: Book; profile: OpeningProgress; save: (update: OpeningUpdate) => void }) {
  const { opening, routes } = book;
  const cards = cardsFor(book, profile);
  const percent = mastery(cards, profile);
  const enabled = routes.filter(({ line }) => profile.choices[lineKey(opening, line)] !== "off");
  const next = enabled.find(({ steps }) => steps.some((step) => step.player && !profile.cards[step.key])) ?? enabled[0] ?? routes[0];
  return <div className="repertoire-row">
    <Link href={lessonUrl(book, next.line.id)} className="repertoire-link">
      <span className={`color-dot ${opening.color}`} aria-hidden="true" />
      <span><strong>{opening.name}</strong><small>Play {opening.color === "white" ? "White" : "Black"} · {enabled.length} of {routes.length} lines</small></span>
    </Link>
    <label className="opening-meter"><progress max={100} value={percent} aria-label={opening.name + " mastery"} />{percent}%</label>
    <select aria-label={opening.name + " priority"} value={profile.choices[opening.id] ?? "primary"}
      onChange={(event) => save({ key: opening.id, choice: event.target.value as "primary" | "secondary" | "off" })}>
      <option value="primary">Primary</option><option value="secondary">Secondary</option><option value="off">Paused</option>
    </select>
  </div>;
}
