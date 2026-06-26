// API client for the wedding RSVP + photo upload SPA.
// Track F owns `submitRsvp`; Track H will extend this file with `uploadPhoto`.

export const API_BASE = (import.meta.env.VITE_API_BASE ?? "").replace(/\/$/, "");

export type RsvpPayload = {
  name: string;
  attending: boolean;
  additionalGuests: string[];
  submittedAt: string; // ISO-8601 with offset
};

export class RsvpError extends Error {
  constructor(public status: number, public code: string) {
    super(code);
    this.name = "RsvpError";
  }
}

export async function submitRsvp(p: RsvpPayload): Promise<void> {
  const res = await fetch(`${API_BASE}/api/rsvp`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(p),
  });
  if (!res.ok) {
    const body: unknown = await res.json().catch(() => ({}));
    let code = "internal";
    if (
      body &&
      typeof body === "object" &&
      "error" in body &&
      typeof (body as { error?: unknown }).error === "string"
    ) {
      code = (body as { error: string }).error;
    }
    throw new RsvpError(res.status, code);
  }
}

// --- Photo upload (Track H) ------------------------------------------------
//
// We use XMLHttpRequest rather than fetch because we need progress events on
// the upload stream, which fetch does not expose in browsers as of the
// current spec.

export type UploadResult = { driveFileId: string; name: string };

// Frozen MIME allowlist — must match CONTRACTS.md §"Photo endpoint" and
// the server's `photos/handler.go` allowlist. Client-side validation here
// lets us fail fast with `UploadError(0,"unsupported_type")` before opening
// an XHR; the server still re-checks.
export const ALLOWED_PHOTO_MIME = [
  "image/jpeg",
  "image/png",
  "image/heic",
  "image/heif",
  "image/webp",
] as const;
export type PhotoMime = (typeof ALLOWED_PHOTO_MIME)[number];

const EXT_TO_MIME: Record<string, PhotoMime> = {
  jpg: "image/jpeg",
  jpeg: "image/jpeg",
  png: "image/png",
  heic: "image/heic",
  heif: "image/heif",
  webp: "image/webp",
};

export class UploadError extends Error {
  constructor(public status: number, public code: string) {
    super(code);
    this.name = "UploadError";
  }
}

export function uploadPhoto(opts: {
  file: File;
  token: string;
  onProgress: (loaded: number, total: number) => void;
  signal?: AbortSignal;
}): Promise<UploadResult> {
  // Client-side MIME validation. Some Android browsers report "" for HEIC
  // selected from the gallery; fall back to the filename extension before
  // refusing.
  const rawMime = (opts.file.type ?? "").toLowerCase();
  let effectiveMime: PhotoMime;
  if ((ALLOWED_PHOTO_MIME as readonly string[]).includes(rawMime)) {
    effectiveMime = rawMime as PhotoMime;
  } else {
    const ext = opts.file.name.split(".").pop()?.toLowerCase() ?? "";
    const inferred = EXT_TO_MIME[ext];
    if (!inferred) {
      return Promise.reject(new UploadError(0, "unsupported_type"));
    }
    effectiveMime = inferred;
  }

  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open("POST", `${API_BASE}/api/photos`);
    xhr.setRequestHeader("Authorization", `Bearer ${opts.token}`);
    xhr.setRequestHeader("Content-Type", effectiveMime);
    xhr.setRequestHeader("X-Filename", opts.file.name);
    xhr.setRequestHeader("X-Last-Modified", String(opts.file.lastModified));
    xhr.setRequestHeader("X-Size", String(opts.file.size));
    xhr.upload.onprogress = (e) => {
      if (e.lengthComputable) opts.onProgress(e.loaded, e.total);
    };
    xhr.onload = () => {
      if (xhr.status >= 200 && xhr.status < 300) {
        try {
          resolve(JSON.parse(xhr.responseText) as UploadResult);
        } catch {
          reject(new UploadError(xhr.status, "bad_response"));
        }
      } else {
        let code = "internal";
        try {
          const parsed = JSON.parse(xhr.responseText) as { error?: string };
          if (parsed && typeof parsed.error === "string") code = parsed.error;
        } catch {
          /* ignore */
        }
        reject(new UploadError(xhr.status, code));
      }
    };
    xhr.onerror = () => reject(new UploadError(0, "network"));
    xhr.onabort = () => reject(new UploadError(0, "aborted"));
    opts.signal?.addEventListener("abort", () => xhr.abort());
    xhr.send(opts.file);
  });
}
