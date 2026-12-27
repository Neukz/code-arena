import { useCallback, useSyncExternalStore } from "react";

// Values set in this page; they win over sessionStorage, which is only a copy.
const memory = new Map<string, string>();
const listeners = new Set<() => void>();

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

function read(key: string): string | null {
  if (memory.has(key)) {
    return memory.get(key)!;
  }
  try {
    return sessionStorage.getItem(key);
  } catch {
    // Storage can be disabled (e.g. blocked by browser settings).
    return null;
  }
}

// useSessionStorage keeps a string in memory and saves a copy in sessionStorage, so it
// survives a reload. The server and the first (hydrating) browser render use
// serverValue, so they match; the stored value replaces it right after hydration.
// Saving is best effort: if sessionStorage is full or disabled, the value still works
// for this page, it is just not kept across reloads.
export function useSessionStorage(
  key: string,
  serverValue: string,
): [string | null, (value: string) => void] {
  const value = useSyncExternalStore(
    subscribe,
    () => read(key),
    () => serverValue,
  );
  const setValue = useCallback(
    (next: string) => {
      memory.set(key, next);
      listeners.forEach((listener) => listener());
      try {
        sessionStorage.setItem(key, next);
      } catch {
        // Not persisted; the value in memory is still used.
      }
    },
    [key],
  );
  return [value, setValue];
}
