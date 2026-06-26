// Track H — photo upload UI.
//
// Mounts the queue, hosts the two file pickers (gallery + camera), renders
// per-file progress with retry, and shows a bottom-of-section CTA when there
// is something to upload. Gated by isUploadVisible / isUploadOpen.
//
// CTA placement: we deliberately do NOT portal into `#cta-slot` because
// Track F's RsvpForm already owns that slot. Instead the "Otpremi" button
// renders inline at the bottom of the Foto section, and only appears once
// the user has actually queued at least one file. See Decisions log.

import { useEffect, useState, type ChangeEvent } from "react";
import { initGoogleAuth, useGoogleAuth } from "../auth";
import { SignInButton } from "./SignInButton";
import { uploadQueue, useUploadQueue, type Entry } from "../uploadQueue";
import { isUploadOpen, isUploadVisible } from "../dates";
import { t } from "../i18n";

type Props = { clientId: string };

// W5: re-evaluate `now` so the section transitions at the open/close
// boundary without a page reload. 60 s polling + visibilitychange means
// "user opens the tab at 23:59:50" is fine and tab-refocus is immediate.
function useTickingNow(intervalMs = 60_000): Date {
  const [now, setNow] = useState(() => new Date());
  useEffect(() => {
    const id = setInterval(() => setNow(new Date()), intervalMs);
    const onVis = () => {
      if (document.visibilityState === "visible") setNow(new Date());
    };
    document.addEventListener("visibilitychange", onVis);
    return () => {
      clearInterval(id);
      document.removeEventListener("visibilitychange", onVis);
    };
  }, [intervalMs]);
  return now;
}

function errLabel(code: string | undefined): string {
  switch (code) {
    case "auth":
      return t.photo.errAuth;
    case "network":
      return t.photo.errNetwork;
    case "unsupported_type":
      return t.photo.errUnsupported;
    case "upload_closed":
      return t.photo.errUploadClosed;
    case "too_large":
      return t.photo.errTooLarge;
    default:
      return t.photo.failed;
  }
}

export function PhotoUpload({ clientId }: Props) {
  const now = useTickingNow();
  const visible = isUploadVisible(now);
  const open = isUploadOpen(now);

  const { email, isSignedIn, signOut } = useGoogleAuth();
  const entries = useUploadQueue();

  useEffect(() => {
    if (!clientId) return;
    void initGoogleAuth(clientId);
  }, [clientId]);

  if (!visible) return null;

  if (!open) {
    return (
      <div className="photoUpload">
        <div className="notice">
          <p className="caps" style={{ marginBottom: 8 }}>
            {t.photo.uploadClosedTitle}
          </p>
          <p style={{ margin: 0 }}>{t.photo.uploadClosedBody}</p>
        </div>
        {entries.length > 0 ? (
          <ul
            className="photoList"
            aria-label={t.photo.sectionTitle}
            aria-live="polite"
            aria-atomic="false"
          >
            {entries.map((e) => (
              <PhotoRow key={e.id} entry={e} disabled onRetry={() => {}} />
            ))}
          </ul>
        ) : null}
      </div>
    );
  }

  if (!isSignedIn) {
    return (
      <div className="photoUpload">
        <p style={{ textAlign: "center" }}>{t.photo.signInPrompt}</p>
        <SignInButton clientId={clientId} />
      </div>
    );
  }

  const pendingCount = entries.filter(
    (e) => e.status === "queued" || e.status === "error",
  ).length;
  const uploadingCount = entries.filter(
    (e) => e.status === "uploading",
  ).length;

  const onPick = (e: ChangeEvent<HTMLInputElement>) => {
    const files = e.target.files ? Array.from(e.target.files) : [];
    if (files.length > 0) uploadQueue.add(files);
    // Reset so re-picking the same file fires onChange again.
    e.currentTarget.value = "";
  };

  return (
    <div className="photoUpload">
      <div className="photoUpload__who">
        <span className="muted">
          {t.photo.signedInAs(email ?? "")}
        </span>
        <button
          type="button"
          className="photoUpload__signOut"
          onClick={signOut}
        >
          {t.photo.signOut}
        </button>
      </div>

      <div className="photoUpload__pickers">
        <label className="btn btn--block">
          {t.photo.addFromGallery}
          <input
            type="file"
            accept="image/*"
            multiple
            onChange={onPick}
            className="photoUpload__fileInput"
          />
        </label>
        <label className="btn btn--block">
          {t.photo.takePhoto}
          <input
            type="file"
            accept="image/*"
            capture="environment"
            onChange={onPick}
            className="photoUpload__fileInput"
          />
        </label>
      </div>

      {entries.length > 0 ? (
        <ul
          className="photoList"
          aria-label={t.photo.sectionTitle}
          aria-live="polite"
          aria-atomic="false"
        >
          {entries.map((e) => (
            <PhotoRow
              key={e.id}
              entry={e}
              disabled={false}
              onRetry={() => uploadQueue.retry(e.id)}
            />
          ))}
        </ul>
      ) : null}

      {entries.length > 0 ? (
        <button
          type="button"
          className="btn btn--filled btn--block photoUpload__cta"
          onClick={() => uploadQueue.start()}
          disabled={pendingCount === 0}
        >
          {uploadingCount > 0 ? t.photo.uploading : t.photo.uploadAll}
        </button>
      ) : null}
    </div>
  );
}

function PhotoRow({
  entry,
  disabled,
  onRetry,
}: {
  entry: Entry;
  disabled: boolean;
  onRetry: () => void;
}) {
  const sizeMb = (entry.file.size / (1024 * 1024)).toFixed(1);
  const statusIcon =
    entry.status === "done"
      ? "✓"
      : entry.status === "already-uploaded"
      ? "✅"
      : entry.status === "error"
      ? "⚠"
      : "↻";
  return (
    <li className={`photoRow photoRow--${entry.status}`}>
      <div className="photoRow__head">
        <span className="photoRow__icon" aria-hidden="true">
          {statusIcon}
        </span>
        <span className="photoRow__name" title={entry.file.name}>
          {entry.file.name}
        </span>
        <span className="photoRow__size muted">{sizeMb} MB</span>
      </div>
      {entry.status === "uploading" ? (
        <progress
          className="photoRow__progress"
          value={entry.progress}
          max={1}
          aria-label={t.photo.uploading}
        />
      ) : null}
      {entry.status === "queued" ? (
        <span className="photoRow__status muted">{t.photo.queued}</span>
      ) : null}
      {entry.status === "already-uploaded" ? (
        <span className="photoRow__status muted">
          {t.photo.alreadyUploaded}
        </span>
      ) : null}
      {entry.status === "error" ? (
        <div className="photoRow__err">
          <span className="photoRow__errText">{errLabel(entry.error)}</span>
          {!disabled ? (
            <button
              type="button"
              className="btn photoRow__retry"
              onClick={onRetry}
            >
              {t.photo.retry}
            </button>
          ) : null}
        </div>
      ) : null}
    </li>
  );
}
