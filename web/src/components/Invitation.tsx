import heartUrl from "../assets/heart.png";
import greeneryLeftUrl from "../assets/greenery-left.png";
import greeneryRightUrl from "../assets/greenery-right.png";
import ringsUrl from "../assets/icon-rings.png";
import cutleryUrl from "../assets/icon-cutlery.png";
import { t } from "../i18n";

// Page 2 of the physical invitation: the white card with the greenery frame and
// the wedding details, rebuilt in markup so the text is selectable/scalable and
// the RSVP button can live at the bottom. The card slides up out of the Cover on
// scroll; tapping the RSVP button morphs it into the RSVP panel.
export function Invitation({ onRsvp }: { onRsvp: () => void }) {
  return (
    <section className="invitation" aria-labelledby="inv-names">
      <img
        src={greeneryLeftUrl}
        alt=""
        aria-hidden="true"
        className="invitation__leaf invitation__leaf--left"
        decoding="async"
      />
      <img
        src={greeneryRightUrl}
        alt=""
        aria-hidden="true"
        className="invitation__leaf invitation__leaf--right"
        decoding="async"
      />

      <div className="invitation__inner">
        {/* Names occupy the top zone that aligns with the cover's V-notch, so at
            rest only the names show through the V. */}
        <div className="invitation__head">
          <h1 id="inv-names" className="invitation__names">
            <span className="script">Majda</span>
            <img
              className="invitation__heart"
              src={heartUrl}
              alt=""
              aria-hidden="true"
            />
            <span className="script">Petar</span>
          </h1>
        </div>

        {/* Everything below the V tip; distributed to always fit one screen. */}
        <div className="invitation__body">
          <p className="invitation__invite caps">{t.invitation.inviteLine}</p>
          <p className="invitation__date script">{t.invitation.date}</p>

          <ul className="invitation__details">
          <li className="invitation__detail">
            <img src={ringsUrl} alt="" aria-hidden="true" className="invitation__icon" />
            <span>
              {t.invitation.ceremonyTime}
              <br />
              <strong className="caps">{t.invitation.ceremonyPlace}</strong>
            </span>
          </li>
          <li className="invitation__detail">
            <img src={cutleryUrl} alt="" aria-hidden="true" className="invitation__icon" />
            <span>
              {t.invitation.dinnerTime}
              <br />
              <strong className="caps">{t.invitation.dinnerPlace}</strong>
            </span>
          </li>
        </ul>

        <p className="invitation__welcome script">{t.invitation.welcome}</p>

        <button
          type="button"
          className="btn btn--filled invitation__rsvp"
          onClick={onRsvp}
        >
          {t.invitation.rsvpCta}
        </button>

          <p className="invitation__confirm caps">{t.invitation.confirmBy}</p>
          <p className="invitation__contacts muted">
            <a className="invitation__contact" href={`tel:${t.invitation.telMajda}`}>
              {t.invitation.contactMajda}
            </a>
            <span className="invitation__contactSep"> · </span>
            <a className="invitation__contact" href={`tel:${t.invitation.telPetar}`}>
              {t.invitation.contactPetar}
            </a>
          </p>
        </div>
      </div>
    </section>
  );
}
