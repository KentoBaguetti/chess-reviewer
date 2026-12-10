import { useEffect, useState } from "react";
import { api } from "../api";
import type { Job } from "../models";
import { ErrorNotice } from "./States";

export function activeJob(job: Job | undefined) {
  return job?.state === "queued" || job?.state === "running";
}

export function useJob(jobId?: string) {
  const [snapshot, setSnapshot] = useState<Job>();
  const [problem, setProblem] = useState<{ jobId: string; error: unknown }>();
  const [revision, setRevision] = useState(0);

  useEffect(() => {
    if (!jobId) return;
    const abort = new AbortController();
    let timer: ReturnType<typeof setTimeout>;
    async function poll() {
      try {
        const job = await api.job(jobId!, abort.signal);
        if (abort.signal.aborted) return;
        setSnapshot(job);
        setProblem(undefined);
        if (activeJob(job)) timer = setTimeout(poll, 850);
      } catch (error) {
        if (abort.signal.aborted) return;
        setProblem({ jobId: jobId!, error });
        timer = setTimeout(poll, 2500);
      }
    }
    void poll();
    return () => {
      abort.abort();
      clearTimeout(timer);
    };
  }, [jobId, revision]);

  return {
    value: snapshot?.id === jobId ? snapshot : undefined,
    error: problem?.jobId === jobId ? problem?.error : undefined,
    reload: () => setRevision((previous) => previous + 1),
  };
}

const stateNames = {
  queued: "Queued",
  running: "Running",
  completed: "Complete",
  failed: "Failed",
  cancelled: "Cancelled",
};

export function JobStatus({ job, onCancel, pending }: { job: Job; onCancel: () => void; pending: boolean }) {
  const { counts } = job;
  return <div className="job-status">
    <div className="job-title">
      <div role="status"><strong>{stateNames[job.state]}</strong>
        {job.state === "running" && job.phase && <span> · {job.phase.replaceAll("_", " ")}</span>}
      </div>
      {activeJob(job) && <button className="text-button" type="button" disabled={pending} onClick={onCancel}>Cancel</button>}
    </div>
    {activeJob(job) && <progress aria-label={`${job.kind === "analysis" ? "Analysis" : "Import"} progress`}
      max={job.total || 1} value={job.total ? Math.min(job.total, job.completed) : undefined} />}
    {job.error && <ErrorNotice error={new Error(job.error.message)} />}
    {counts && <dl className="job-counts">
      {Object.entries(counts).map(([key, value]) => <div key={key}><dt>{key}</dt><dd>{value}</dd></div>)}
    </dl>}
  </div>;
}
