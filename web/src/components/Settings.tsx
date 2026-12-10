import { useRef, useState } from "react";
import type { FormEvent } from "react";
import { api } from "../api";
import type { RestorePreview, Status } from "../models";
import type { Resource } from "../resources";
import { ErrorNotice, LoadState } from "./States";

export function Settings({ status }: { status: Resource<Status> }) {
  const [revision, setRevision] = useState(0);
  return <>
    <div className="page-heading"><h1>Settings</h1></div>
    <div className="settings-layout">
      <LoadState resource={status}>{(value) => <Preferences key={revision}
        status={value} onSaved={status.reload} />}</LoadState>
      <Backup onRestored={() => { setRevision((value) => value + 1); status.reload(); }} />
    </div>
  </>;
}

function Preferences({ status, onSaved }: { status: Status; onSaved: () => void }) {
  const [zone, setZone] = useState(status.timezone);
  const [username, setUsername] = useState(status.username ?? "");
  const [pending, setPending] = useState(false);
  const [saved, setSaved] = useState(false);
  const [error, setError] = useState<unknown>();

  async function save(event: FormEvent) {
    event.preventDefault();
    setSaved(false);
    setError(undefined);
    setPending(true);
    try {
      await api.saveSettings({ timezone: zone.trim(), username: username.trim() || null });
      setSaved(true);
      onSaved();
    } catch (problem) {
      setError(problem);
    } finally {
      setPending(false);
    }
  }
  return <section className="settings-panel">
    <h2>Local service</h2>
    <dl className="settings-summary">
      <div><dt>Stockfish</dt><dd>{status.engineAvailable ? "Available" : "Unavailable"}</dd></div>
      <div><dt>Service version</dt><dd>{status.version}</dd></div>
    </dl>
    {!status.engineAvailable && <p className="muted">Set the Stockfish executable with <code>CHESSLAB_STOCKFISH</code> when starting the service.</p>}
    <form onSubmit={(event) => { void save(event); }}>
      <label className="settings-field">Practice timezone
        <input value={zone} placeholder="America/Vancouver" onChange={(event) => setZone(event.target.value)} required />
      </label>
      <label className="settings-field">Saved Chess.com username
        <input value={username} onChange={(event) => setUsername(event.target.value)} autoComplete="off" autoCapitalize="none" />
      </label>
      <button type="submit" className="primary" disabled={pending || !zone.trim()}>{pending ? "Saving…" : "Save settings"}</button>
      {saved && <p className="notice" role="status">Settings saved.</p>}
      {error !== undefined && <ErrorNotice error={error} />}
    </form>
  </section>;
}

interface SelectedBackup {
  name: string;
  raw: string;
  preview: RestorePreview;
}

function Backup({ onRestored }: { onRestored: () => void }) {
  const input = useRef<HTMLInputElement>(null);
  const [selected, setSelected] = useState<SelectedBackup>();
  const [restored, setRestored] = useState(false);
  const [error, setError] = useState<unknown>();
  const [pending, setPending] = useState(false);

  async function preview(file?: File) {
    if (!file) return;
    setPending(true);
    setSelected(undefined);
    setRestored(false);
    setError(undefined);
    try {
      const raw = await file.text();
      setSelected({ name: file.name, raw, preview: await api.previewRestore(raw) });
    } catch (problem) {
      setError(problem);
    } finally {
      setPending(false);
    }
  }

  async function restore() {
    if (!selected || pending) return;
    setPending(true);
    setError(undefined);
    try {
      await api.restore(selected.raw, selected.preview.token);
      localStorage.removeItem("chesslab.lastRefresh");
      localStorage.removeItem("chesslab.lastRefreshJob");
      setRestored(true);
      setSelected(undefined);
      onRestored();
    } catch (problem) {
      setError(problem);
    } finally {
      setPending(false);
    }
  }

  return <section className="settings-panel">
    <h2>Backup and restore</h2>
    <p>Save a copy of your games, review history, and practice schedule.</p>
    <div className="action-row">
      <a href="/api/v1/backup" download="chesslab-backup.json" className="secondary">Download backup</a>
      <button type="button" className="secondary" disabled={pending} onClick={() => input.current?.click()}>Choose backup</button>
      <input type="file" ref={input} accept="application/json,.json" hidden onChange={(event) => {
        void preview(event.target.files?.[0]);
        event.target.value = "";
      }} />
    </div>
    {selected && <div className="restore-preview">
      <h3>Restore preview</h3>
      <p>Restoring <strong>{selected.name}</strong> replaces your current local data.</p>
      <dl>{Object.entries(selected.preview.counts).map(([name, count]) =>
        <div key={name}><dt>{name.replaceAll("_", " ")}</dt><dd>{count}</dd></div>)}</dl>
      <div className="action-row">
        <button className="primary" type="button" disabled={pending} onClick={() => { void restore(); }}>
          {pending ? "Restoring…" : "Restore backup"}
        </button>
        <button className="secondary" type="button" disabled={pending} onClick={() => setSelected(undefined)}>Cancel</button>
      </div>
    </div>}
    {pending && !selected && <p role="status">Checking backup…</p>}
    {restored && <p className="notice" role="status">Backup restored.</p>}
    {error !== undefined && <ErrorNotice error={error} />}
  </section>;
}
