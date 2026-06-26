# Frozen Contracts

This file is the single source of truth for API shapes, env var names, storage
layout, and pinned dates. **Do not change anything here without coordinating
with every active track.** If a shape must change, raise it before merging.

---

## RSVP endpoint

`POST /api/rsvp`

**Headers**
- `Content-Type: application/json`
- No auth.

**Body**
```json
{
  "name": "string, 1..120 chars",
  "attending": true,
  "additionalGuests": ["string", "..."],
  "submittedAt": "ISO-8601 with offset"
}
```

**Responses**
- `200 {"ok": true}`
- `400 {"error":"validation"}`
- `403 {"error":"deadline_passed"}`
- `500 {"error":"internal"}`

---

## Photo endpoint

`POST /api/photos`

**Headers**
- `Authorization: Bearer <Google ID token>`
- `Content-Type: image/jpeg | image/png | image/heic | image/heif | image/webp`
- `X-Filename: <original filename>`
- `X-Last-Modified: <unix ms>`
- `X-Size: <bytes>`

**Body** — raw file bytes (no multipart).

**Responses**
- `200 {"driveFileId":"...","name":"..."}`
- `401 {"error":"auth"}`
- `403 {"error":"upload_closed"}`
- `415 {"error":"unsupported_type"}`
- `500 {"error":"internal"}`

---

## Sheet schema

Single sheet `Sheet1`. Header row, in this exact order:

| timestamp | name | attending | additional_guests_csv | source_ip_hash |
|-----------|------|-----------|-----------------------|----------------|

- `timestamp`: ISO-8601 with offset.
- `attending`: literal `TRUE` / `FALSE`.
- `additional_guests_csv`: comma-space joined (`"Marko, Lara"`).
- `source_ip_hash`: `sha256(realIP + IP_HASH_SALT)`, hex.

---

## Drive layout

Under `DRIVE_PARENT_FOLDER_ID`, a subfolder named **exactly the lowercased
uploader email**. Filename = original `X-Filename`; on collision, append
` (2)`, ` (3)`, … to the base name (before the extension).

---

## Env vars — server

| Name | Purpose |
|------|---------|
| `GOOGLE_APPLICATION_CREDENTIALS_JSON` | Service account JSON (full content, not a path) for Sheets + Drive |
| `SHEET_ID` | Spreadsheet ID for RSVP data |
| `DRIVE_PARENT_FOLDER_ID` | Drive folder ID under which per-email subfolders are created |
| `ALLOWED_ORIGIN` | CORS allow-list (single origin or `*` in dev) |
| `RSVP_DEADLINE` | ISO-8601 with offset, inclusive |
| `UPLOAD_OPEN` | ISO-8601 with offset, inclusive |
| `UPLOAD_CLOSE` | ISO-8601 with offset, inclusive |
| `IP_HASH_SALT` | Random string for IP hashing |
| `PORT` | HTTP port (Cloud Run injects `8080`) |
| `GOOGLE_OAUTH_AUDIENCE` | OAuth Web Client ID — audience expected in incoming Google ID tokens (matches `VITE_GOOGLE_CLIENT_ID`) |

## Env vars — web

| Name | Purpose |
|------|---------|
| `VITE_GOOGLE_CLIENT_ID` | OAuth Web Client ID for Google Sign-In |
| `VITE_API_BASE` | Backend base URL (empty string in production when SPA is served from the same origin) |

---

## Pinned dates

Use these strings verbatim in both backend env and frontend `dates.ts`:

- `RSVP_DEADLINE = 2026-08-16T23:59:59+02:00`
- `UPLOAD_OPEN   = 2026-09-02T00:00:00+02:00`
- `UPLOAD_CLOSE  = 2026-09-06T23:59:59+02:00`

All times are `Europe/Zagreb` (`+02:00` in September, `+02:00` in mid-August
during DST).

---

## Design tokens (sampled from the invitation PDF)

| Token | Hex | Use |
|-------|-----|-----|
| `--color-sage` | `#889976` | Cover hero background |
| `--color-copper` | `#723400` | Script, icons, accent strokes |
| `--color-fg` | `#2a1c0e` | Body text |
| `--color-bg` | `#ffffff` | Page background |

Fonts (free, loaded from Google Fonts with `display=swap`):
- **Pinyon Script** (script) — fallback `Allura`, then `cursive`.
- **Cormorant Garamond** + **Cormorant SC** (display + body caps).

Image assets live in `web/src/assets/`:
`cover.png`, `monogram.png`, `heart.png`, `decor-top-left.png`,
`decor-top-right.png`, `decor-left.png`, `decor-bottom-right.png`,
`icon-rings.png`, `icon-cutlery.png`.

---

## Couple + venue details (for `i18n.ts`)

- Names: Majda & Petar
- Wedding date: 04. rujna 2026.
- Ceremony: 17:00, Crkva Sv. Klare
- Dinner: 19:00, Restoran Lido
- RSVP deadline label: 16.08.2026.
- Contacts: Majda 098 195 73 84, Petar 091 250 13 89
