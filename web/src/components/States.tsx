import type { ReactNode } from "react";
import { errorMessage } from "../errors";
import type { Resource } from "../resources";

export function Loading({ text = "Loading…" }: { text?: string }) {
  return <div className="loading" role="status"><span aria-hidden="true" />{text}</div>;
}

export function ErrorNotice({ error, retry, retryLabel = "Try again" }: { error: unknown; retry?: () => void; retryLabel?: string }) {
  return <div className="notice notice-error" role="alert">
    <p>{errorMessage(error)}</p>
    {retry && <button type="button" className="text-button" onClick={retry}>{retryLabel}</button>}
  </div>;
}

export function LoadState<T>({ resource, children }: { resource: Resource<T>; children: (value: T) => ReactNode }) {
  if (resource.error) return <ErrorNotice error={resource.error} retry={resource.reload} />;
  if (resource.value === undefined) return <Loading />;
  return children(resource.value);
}

export function EmptyState({ title, children }: { title: string; children?: ReactNode }) {
  return <div className="empty-state"><h2>{title}</h2>{children}</div>;
}
