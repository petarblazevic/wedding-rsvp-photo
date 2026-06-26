// Track H — upload queue (FE-overhauled).
// Pure TS, no React imports in the core class. A tiny `useUploadQueue` hook at
// the bottom bridges to components via useSyncExternalStore.
//
// Resume behavior: a localStorage log (`upload_log_v1`) records every
// successful upload keyed by `name|size|lastModified`. When the user re-adds
// a file we've seen before, it is marked `already-uploaded` (distinct from
// fresh `done`) with its previously returned driveFileId — so reloading the
// tab mid-upload and re-selecting the same files does not re-upload anything
// that already made it to Drive.
//
// Singleton: the queue is module-scoped (`uploadQueue`). React components
// just consume it via `useUploadQueue()`. Cancellation is plumbed via a
// per-run AbortController; auth-state transitions auto-resume queued / auth-
// errored work.

import { useRef, useSyncExternalStore } from "react";
import { uploadPhoto, UploadError, type UploadResult } from "./api";
import { getIdToken, isSignedIn, signOut, subscribe as subscribeAuth } from "./auth";

export type EntryStatus =
  | "queued"
  | "uploading"
  | "done"
  | "already-uploaded"
  | "error";

export type Entry = {
  id: string; // crypto.randomUUID()
  file: File;
  key: string; // name|size|lastModified
  status: EntryStatus;
  progress: number; // 0..1
  driveFileId?: string;
  error?: string; // code from UploadError
};

type LogRow = {
  key: string;
  driveFileId: string;
  name: string;
  size: number;
  at: number;
};

const LOG_KEY = "upload_log_v1";
const LOG_TRIM = 500;

export class UploadQueue {
  private entries: readonly Entry[] = [];
  private running = 0;
  private readonly concurrency = 2;
  private listeners = new Set<() => void>();
  private log: LogRow[];
  private autoStart = false;
  private inflight = new Map<string, AbortController>();

  constructor() {
    this.log = this.readLog();
    // Auto-resume on sign-in transitions (W4). The queue is a singleton so
    // lifetime == app lifetime; no unsubscribe needed.
    subscribeAuth(() => {
      if (!isSignedIn()) return;
      // Flip auth-errored entries back to queued so kick() picks them up.
      let changed = false;
      const next = this.entries.map((e) => {
        if (e.status === "error" && e.error === "auth") {
          changed = true;
          return { ...e, status: "queued" as const, error: undefined, progress: 0 };
        }
        return e;
      });
      if (changed) {
        this.entries = next;
        this.emit();
      }
      if (this.hasResumableWork()) this.kick();
    });
  }

  subscribe(fn: () => void): () => void {
    this.listeners.add(fn);
    return () => {
      this.listeners.delete(fn);
    };
  }

  snapshot(): readonly Entry[] {
    return this.entries;
  }

  add(files: File[]): void {
    const additions: Entry[] = [];
    for (const f of files) {
      const key = `${f.name}|${f.size}|${f.lastModified}`;
      const existing = this.log.find((r) => r.key === key);
      additions.push({
        id: crypto.randomUUID(),
        file: f,
        key,
        // Distinct `already-uploaded` so the UI can label it differently
        // from a fresh `done` row in the current session (W8).
        status: existing ? "already-uploaded" : "queued",
        progress: existing ? 1 : 0,
        driveFileId: existing?.driveFileId,
      });
    }
    this.entries = [...this.entries, ...additions];
    this.emit();
    if (this.autoStart) this.kick();
  }

  retry(id: string): void {
    this.entries = this.entries.map((e) =>
      e.id === id && e.status === "error"
        ? { ...e, status: "queued", error: undefined, progress: 0 }
        : e,
    );
    this.emit();
    this.kick();
  }

  start(): void {
    this.autoStart = true;
    this.kick();
  }

  /** Abort an in-flight upload. Safe to call for ids not currently running. */
  cancel(id: string): void {
    this.inflight.get(id)?.abort();
  }

  /** Abort every in-flight upload. */
  cancelAll(): void {
    for (const ac of this.inflight.values()) ac.abort();
  }

  private hasResumableWork(): boolean {
    return this.entries.some(
      (e) =>
        e.status === "queued" ||
        (e.status === "error" && e.error === "auth"),
    );
  }

  private kick(): void {
    while (this.running < this.concurrency) {
      const next = this.entries.find((e) => e.status === "queued");
      if (!next) return;
      // W3: bump `running` BEFORE update(). update() calls emit() synchronously
      // which can re-enter kick() via a React render; incrementing first
      // guarantees the "<= concurrency in flight" invariant cannot be
      // transiently violated.
      this.running++;
      this.update(next.id, { status: "uploading", progress: 0 });
      void this.runOne(next.id);
    }
  }

  private async runOne(id: string): Promise<void> {
    const entry = this.entries.find((e) => e.id === id);
    if (!entry) {
      this.running--;
      return;
    }
    const token = getIdToken();
    if (!token) {
      this.update(id, { status: "error", error: "auth" });
      this.running--;
      // Do not loop on auth errors; the auth subscription in the constructor
      // will flip this row back to `queued` once the user signs in again.
      return;
    }
    const ac = new AbortController();
    this.inflight.set(id, ac);
    try {
      const res: UploadResult = await uploadPhoto({
        file: entry.file,
        token,
        signal: ac.signal,
        onProgress: (loaded, total) =>
          this.update(id, {
            progress: total > 0 ? loaded / total : 0,
          }),
      });
      this.update(id, {
        status: "done",
        progress: 1,
        driveFileId: res.driveFileId,
      });
      this.appendLog({
        key: entry.key,
        driveFileId: res.driveFileId,
        name: entry.file.name,
        size: entry.file.size,
        at: Date.now(),
      });
    } catch (err) {
      const code = err instanceof UploadError ? err.code : "network";
      this.update(id, { status: "error", error: code });
      if (err instanceof UploadError && err.status === 401) signOut();
    } finally {
      this.inflight.delete(id);
      this.running--;
      this.kick();
    }
  }

  private update(id: string, patch: Partial<Entry>): void {
    this.entries = this.entries.map((e) =>
      e.id === id ? { ...e, ...patch } : e,
    );
    this.emit();
  }

  private emit(): void {
    for (const l of this.listeners) l();
  }

  private readLog(): LogRow[] {
    try {
      const raw = localStorage.getItem(LOG_KEY);
      const parsed = raw ? (JSON.parse(raw) as unknown) : [];
      return Array.isArray(parsed) ? (parsed as LogRow[]) : [];
    } catch {
      return [];
    }
  }

  private appendLog(row: LogRow): void {
    this.log = [...this.log, row].slice(-LOG_TRIM);
    try {
      localStorage.setItem(LOG_KEY, JSON.stringify(this.log));
    } catch {
      /* quota or disabled storage — non-fatal */
    }
  }
}

// Module-level singleton. The whole app shares one queue so re-mounting the
// PhotoUpload component (e.g. after the upload window opens) does not drop
// in-flight work or pending state.
export const uploadQueue = new UploadQueue();

// React bridge — same cached-snapshot pattern Track G uses for useGoogleAuth.
// The internal `entries` array reference changes only on real updates (every
// mutator builds a new array), so identity-based comparison is sufficient.
export function useUploadQueue(q: UploadQueue = uploadQueue): readonly Entry[] {
  const cache = useRef<readonly Entry[]>(q.snapshot());
  return useSyncExternalStore(
    (l) => q.subscribe(l),
    () => {
      const s = q.snapshot();
      if (s !== cache.current) cache.current = s;
      return cache.current;
    },
    () => cache.current,
  );
}
