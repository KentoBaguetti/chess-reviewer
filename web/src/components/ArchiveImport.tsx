import { useEffect, useState } from "react";
import type { FormEvent } from "react";
import { api } from "../api";
import { useResource } from "../resources";
import { activeJob, JobStatus, useJob } from "./Jobs";
import { ErrorNotice } from "./States";

function lastRefreshDate() {
  try {
    const timestamp = localStorage.getItem("chesslab.lastRefresh");
    return timestamp && Number.isFinite(Date.parse(timestamp)) ? timestamp : null;
  } catch {
    return null;
  }
}

export function ArchiveImport({ onImported }: { onImported: () => void }) {
  const service = useResource(api.status, "archive-status");
  const recent = useResource(api.jobs, "archive-jobs");
  const [username, setUsername] = useState<string>();
  const [jobId, setJobId] = useState<string>();
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<unknown>();
  const [lastRefresh, setLastRefresh] = useState(lastRefreshDate);
  const initial = recent.value?.items.find(({ kind }) => kind === "chesscom");
  const job = useJob(jobId ?? initial?.id);
  const now = job.value ?? (jobId ? undefined : initial);
  const active = activeJob(now);
  const name = username ?? service.value?.username ?? "";
  const importedCount = now?.counts?.imported;
  const latestRefresh = now?.state === "completed" ? now.id : undefined;

  useEffect(() => {
    if (importedCount !== undefined || latestRefresh) onImported();
  }, [importedCount, latestRefresh]); // Refresh only as imported data becomes available.

  useEffect(() => {
    if (!latestRefresh) return;
    const finishedAt = new Date().toISOString();
    try {
      if (localStorage.getItem("chesslab.lastRefreshJob") === latestRefresh) return;
      localStorage.setItem("chesslab.lastRefresh", finishedAt);
      localStorage.setItem("chesslab.lastRefreshJob", latestRefresh);
    } catch {
      // The import still works when the browser blocks local storage.
    }
    setLastRefresh(finishedAt);
  }, [latestRefresh]);

  async function refresh(event?: FormEvent, older = false) {
    event?.preventDefault();
    if (!name.trim() || pending || active) return;
    setError(undefined);
    setPending(true);
    try {
      const result = await api.importChesscom(name.trim(), older);
      setJobId(result.jobId);
      job.reload();
    } catch (problem) {
      setError(problem);
    } finally {
      setPending(false);
    }
  }

  async function cancel() {
    if (!now || pending) return;
    setPending(true);
    setError(undefined);
    try {
      await api.cancel(now.id);
      job.reload();
    } catch (problem) {
      setError(problem);
    } finally {
      setPending(false);
    }
  }

  return <form className="import-form" onSubmit={refresh}>
    <h2>Import from Chess.com</h2>
    <div className="import-input">
      <label htmlFor="chesscom-username">Chess.com username</label>
      <input id="chesscom-username" name="username" autoComplete="off" autoCapitalize="none"
        value={name} onChange={(event) => setUsername(event.target.value)} />
    </div>
    <div className="import-actions">
      <div className="action-row">
        <button type="submit" className="primary" disabled={pending || active || !name.trim()}>
          {active ? "Refreshing…" : now?.state === "failed" ? "Retry refresh" : "Refresh games"}
        </button>
        <button type="button" className="secondary" disabled={pending || active || !name.trim()} onClick={() => { void refresh(undefined, true); }}>
          Load older games
        </button>
      </div>
      {lastRefresh && <small>Last refreshed {new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeStyle: "short" }).format(new Date(lastRefresh))}</small>}
    </div>
    {now && <JobStatus job={now} pending={pending} onCancel={() => { void cancel(); }} />}
    {error !== undefined && <ErrorNotice error={error} />}
    {job.error !== undefined && <ErrorNotice error={job.error} retry={job.reload} />}
  </form>;
}
