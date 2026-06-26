// Google Identity Services (GIS) integration — module-state singleton.
// No React imports in the core module-state functions; the hook at the bottom
// is the only React touchpoint. Track H consumes `useGoogleAuth` to gate
// uploads and `getIdToken()` for the Authorization: Bearer header.

import { useSyncExternalStore } from "react";

// --- Minimal type shim for GIS. We intentionally avoid taking a dep on
// @types/google.accounts; only the surface we actually call is declared.
declare global {
  // eslint-disable-next-line @typescript-eslint/no-namespace
  namespace google.accounts.id {
    interface CredentialResponse {
      credential: string;
    }
    function initialize(c: {
      client_id: string;
      callback: (resp: CredentialResponse) => void;
      auto_select?: boolean;
      use_fedcm_for_prompt?: boolean;
    }): void;
    function renderButton(
      el: HTMLElement,
      c: {
        type?: "standard" | "icon";
        size?: "small" | "medium" | "large";
        shape?: "rectangular" | "pill" | "circle" | "square";
        text?: "signin_with" | "signup_with" | "continue_with" | "signin";
        locale?: string;
        width?: number;
      },
    ): void;
    function disableAutoSelect(): void;
  }
}

type State = {
  initialized: boolean;
  clientId: string | null;
  idToken: string | null;
  email: string | null;
  expiresAt: number | null; // ms epoch
};

const state: State = {
  initialized: false,
  clientId: null,
  idToken: null,
  email: null,
  expiresAt: null,
};

type Listener = () => void;
const listeners = new Set<Listener>();
function emit() {
  for (const l of listeners) l();
}

export function subscribe(l: Listener): () => void {
  listeners.add(l);
  return () => {
    listeners.delete(l);
  };
}

export function getEmail(): string | null {
  return state.email;
}

export function isSignedIn(): boolean {
  // 10s safety margin so we don't hand out a token that's about to expire
  // mid-request.
  return !!state.idToken && (state.expiresAt ?? 0) > Date.now() + 10_000;
}

export function getIdToken(): string | null {
  return isSignedIn() ? state.idToken : null;
}

export async function initGoogleAuth(clientId: string): Promise<void> {
  if (state.initialized) return;
  await waitForGis();
  google.accounts.id.initialize({
    client_id: clientId,
    callback: handleCredential,
    auto_select: false,
    use_fedcm_for_prompt: true,
  });
  state.initialized = true;
  state.clientId = clientId;
}

export function renderSignInButton(el: HTMLElement): void {
  if (!state.initialized) throw new Error("call initGoogleAuth() first");
  google.accounts.id.renderButton(el, {
    type: "standard",
    size: "large",
    shape: "pill",
    text: "signin_with",
    locale: "hr",
    width: 280, // fits a 320px phone with margin
  });
}

export function signOut(): void {
  if (!state.initialized) return;
  google.accounts.id.disableAutoSelect();
  state.idToken = null;
  state.email = null;
  state.expiresAt = null;
  emit();
}

function handleCredential(resp: google.accounts.id.CredentialResponse): void {
  const tok = resp.credential;
  const payload = decodeJwt(tok);
  state.idToken = tok;
  state.email = (payload.email ?? "").toLowerCase();
  state.expiresAt = (payload.exp ?? 0) * 1000;
  emit();
}

function decodeJwt(tok: string): { email?: string; exp?: number } {
  const parts = tok.split(".");
  const p = parts[1];
  if (!p) return {};
  try {
    const b64 = p.replace(/-/g, "+").replace(/_/g, "/");
    const bin = atob(b64);
    const bytes = Uint8Array.from(bin, (c) => c.charCodeAt(0));
    const json = new TextDecoder("utf-8").decode(bytes);
    return JSON.parse(json) as { email?: string; exp?: number };
  } catch {
    return {};
  }
}

function waitForGis(): Promise<void> {
  return new Promise((resolve) => {
    const tryOnce = () => {
      if (
        typeof google !== "undefined" &&
        typeof google.accounts !== "undefined" &&
        google.accounts.id
      ) {
        return resolve();
      }
      setTimeout(tryOnce, 100);
    };
    tryOnce();
  });
}

// --- React hook -------------------------------------------------------------
//
// useSyncExternalStore demands a stable snapshot reference when nothing
// changed; returning `{ email, isSignedIn }` fresh each call triggers
// "Maximum update depth exceeded" because React compares by Object.is.
// Cache the last snapshot and only replace it when the underlying values
// actually differ.

type Snapshot = {
  email: string | null;
  isSignedIn: boolean;
  signOut: typeof signOut;
};

let snapshot: Snapshot = {
  email: null,
  isSignedIn: false,
  signOut,
};

function getSnapshot(): Snapshot {
  const nextEmail = state.email;
  const nextSignedIn = isSignedIn();
  if (
    nextEmail === snapshot.email &&
    nextSignedIn === snapshot.isSignedIn
  ) {
    return snapshot;
  }
  snapshot = { email: nextEmail, isSignedIn: nextSignedIn, signOut };
  return snapshot;
}

// Stable SSR snapshot — never mutated.
const ssrSnapshot: Snapshot = {
  email: null,
  isSignedIn: false,
  signOut,
};
function getServerSnapshot(): Snapshot {
  return ssrSnapshot;
}

export function useGoogleAuth(): Snapshot {
  return useSyncExternalStore(subscribe, getSnapshot, getServerSnapshot);
}
