import { useEffect, useState } from "react";

export interface Resource<T> {
  value?: T;
  error?: unknown;
  loading: boolean;
  reload: () => void;
}

export function useResource<T>(load: (signal: AbortSignal) => Promise<T>, key: string | number): Resource<T> {
  const [revision, setRevision] = useState(0);
  const [state, setState] = useState<Omit<Resource<T>, "reload"> & { key: string | number; revision: number }>(
    { key, revision, loading: true },
  );

  useEffect(() => {
    const abort = new AbortController();
    load(abort.signal).then(
      (value) => {
        if (!abort.signal.aborted) setState({ key, revision, value, loading: false });
      },
      (error: unknown) => {
        if (!abort.signal.aborted) setState({ key, revision, error, loading: false });
      },
    );
    return () => abort.abort();
  }, [key, revision]); // The key represents changes to arguments captured by load.

  const current = state.key === key && state.revision === revision;
  return {
    value: state.key === key ? state.value : undefined,
    error: current ? state.error : undefined,
    loading: !current || state.loading,
    reload: () => setRevision((value) => value + 1),
  };
}
