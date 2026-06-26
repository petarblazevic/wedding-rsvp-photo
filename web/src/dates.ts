// Pinned dates — keep in lockstep with CONTRACTS.md and the server env.
// All instants are Europe/Zagreb (+02:00 during DST, which covers both
// August and September 2026).

export const RSVP_DEADLINE = new Date("2026-08-16T23:59:59+02:00");
export const UPLOAD_OPEN = new Date("2026-09-02T00:00:00+02:00");
export const UPLOAD_CLOSE = new Date("2026-09-06T23:59:59+02:00");

export function isRsvpOpen(now: Date = new Date()): boolean {
  return now <= RSVP_DEADLINE;
}

export function isUploadOpen(now: Date = new Date()): boolean {
  return now >= UPLOAD_OPEN && now <= UPLOAD_CLOSE;
}

// Photo section is hidden entirely before UPLOAD_OPEN; once open, it remains
// visible afterwards so guests see the closed-window message.
export function isUploadVisible(now: Date = new Date()): boolean {
  return now >= UPLOAD_OPEN;
}
