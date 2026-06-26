import { t } from "../i18n";

// Page 1: the sage-green cover. It has NO names of its own — instead a V-shaped
// hole (clip-path, see styles.css) is cut out of the green so the invitation
// behind it shows through the V (its names appear in the notch). Scrolling
// slides the whole cover straight down (App.tsx), so the invitation emerges
// from the cover.
export function Cover() {
  return (
    <div className="cover" aria-hidden="true">
      <div className="cover__hint">
        <span className="cover__hintText">{t.invitation.scrollHint}</span>
        <span className="cover__chevron" />
      </div>
    </div>
  );
}
