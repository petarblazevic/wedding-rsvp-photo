import { useEffect, useState } from "react";
import { Cover } from "./components/Cover";
import { Invitation } from "./components/Invitation";
import { RsvpForm } from "./components/RsvpForm";
import { PhotoUpload } from "./components/PhotoUpload";
import { t } from "./i18n";
import { isUploadVisible } from "./dates";

const GOOGLE_CLIENT_ID = (import.meta.env.VITE_GOOGLE_CLIENT_ID as string | undefined) ?? "";

// Finish the slide before the absolute bottom of the scroll track, so the last
// stretch is a stable "cover gone" zone (robust to mobile dynamic toolbars and
// overscroll bounce).
const REVEAL_FRACTION = 0.85;

export default function App() {
  // The invitation is the home page; tapping its RSVP button morphs it into the
  // full-screen RSVP panel. The X on the panel returns home.
  const [rsvpOpen, setRsvpOpen] = useState(false);
  const showPhotoSection = isUploadVisible();

  // Reveal: the cover and invitation are both fixed full-screen, cover on top.
  // Scrolling slides the cover straight down off the screen, uncovering the
  // (stationary) invitation underneath — like lifting a cover off a card.
  useEffect(() => {
    const cover = document.querySelector<HTMLElement>(".cover");
    if (!cover) return;

    // Always start on the cover, regardless of the browser restoring scroll.
    if ("scrollRestoration" in history) history.scrollRestoration = "manual";
    window.scrollTo(0, 0);

    let raf = 0;
    const apply = () => {
      raf = 0;
      const max = document.documentElement.scrollHeight - window.innerHeight;
      const denom = max * REVEAL_FRACTION;
      const p = denom > 0 ? Math.min(1, Math.max(0, window.scrollY / denom)) : 1;
      if (p >= 1) {
        // Fully open: park it off-screen and hide it so no sliver can show at
        // the bottom when the dynamic toolbar shifts or you overscroll.
        cover.style.transform = "translate3d(0, 100%, 0)";
        cover.style.visibility = "hidden";
      } else {
        cover.style.transform = `translate3d(0, ${(p * 100).toFixed(2)}%, 0)`;
        cover.style.visibility = "visible";
      }
    };
    const onScroll = () => {
      if (!raf) raf = requestAnimationFrame(apply);
    };
    apply();
    window.addEventListener("scroll", onScroll, { passive: true });
    window.addEventListener("resize", onScroll);
    return () => {
      window.removeEventListener("scroll", onScroll);
      window.removeEventListener("resize", onScroll);
      if (raf) cancelAnimationFrame(raf);
    };
  }, []);

  return (
    <>
      {/* `.stage` is the scroll track; cover + invitation are fixed siblings.
          App slides the cover down on scroll to reveal the invitation. */}
      <div className="stage" aria-hidden={rsvpOpen} />
      <Invitation onRsvp={() => setRsvpOpen(true)} />
      <Cover />

      {rsvpOpen ? (
        <RsvpPanel
          showPhotoSection={showPhotoSection}
          onClose={() => setRsvpOpen(false)}
        />
      ) : null}
    </>
  );
}

function RsvpPanel({
  showPhotoSection,
  onClose,
}: {
  showPhotoSection: boolean;
  onClose: () => void;
}) {
  // Lock background scroll while the panel is open and wire Escape to close.
  useEffect(() => {
    const prev = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKey);
    return () => {
      document.body.style.overflow = prev;
      window.removeEventListener("keydown", onKey);
    };
  }, [onClose]);

  return (
    <div
      className="rsvpPanel"
      role="dialog"
      aria-modal="true"
      aria-label={t.rsvp.sectionTitle}
    >
      <button
        type="button"
        className="rsvpPanel__close"
        onClick={onClose}
        aria-label={t.invitation.close}
      >
        <span aria-hidden="true">×</span>
      </button>

      <div className="rsvpPanel__scroll">
        <div className="rsvpPanel__inner container">
          <h2 className="section__title">{t.rsvp.sectionTitle}</h2>
          <RsvpForm />

          {showPhotoSection ? (
            <section
              id="foto"
              className="section"
              aria-labelledby="foto-title"
            >
              <h2 id="foto-title" className="section__title">
                {t.photo.sectionTitle}
              </h2>
              <PhotoUpload clientId={GOOGLE_CLIENT_ID} />
            </section>
          ) : null}
        </div>

        {/* Portal target for RsvpForm's sticky submit CTA. */}
        <div className="stickyCta" id="cta-slot" />
      </div>
    </div>
  );
}
