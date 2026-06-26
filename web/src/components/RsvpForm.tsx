import { useEffect, useReducer, useState } from "react";
import { createPortal } from "react-dom";
import { t } from "../i18n";
import { isRsvpOpen } from "../dates";
import { submitRsvp, RsvpError, type RsvpPayload } from "../api";
import { GuestList, type GuestEntry, makeGuestEntry } from "./GuestList";

type Status = "idle" | "submitting" | "done" | "error";

type State = {
  name: string;
  attending: boolean | null;
  guests: GuestEntry[];
  status: Status;
  errorMessage?: string;
  validationMessage?: string;
  // The payload that was successfully submitted (or restored from storage).
  submitted?: RsvpPayload;
  // True after the server told us the deadline already passed.
  deadlinePassed: boolean;
};

type Action =
  | { type: "setName"; value: string }
  | { type: "setAttending"; value: boolean }
  | { type: "setGuests"; value: GuestEntry[] }
  | { type: "submitStart" }
  | { type: "submitOk"; payload: RsvpPayload }
  | { type: "submitError"; message: string }
  | { type: "deadlinePassed" }
  | { type: "validation"; message: string }
  | { type: "resetForEdit"; from: RsvpPayload }
  | { type: "rehydrate"; payload: RsvpPayload };

const STORAGE_AT = "rsvp_submitted_at";
const STORAGE_PAYLOAD = "rsvp_last_payload";

function initialState(): State {
  return {
    name: "",
    attending: null,
    guests: [],
    status: "idle",
    deadlinePassed: false,
  };
}

function reducer(state: State, action: Action): State {
  switch (action.type) {
    case "setName":
      return { ...state, name: action.value, validationMessage: undefined };
    case "setAttending":
      return { ...state, attending: action.value };
    case "setGuests":
      return { ...state, guests: action.value };
    case "submitStart":
      return { ...state, status: "submitting", errorMessage: undefined };
    case "submitOk":
      return {
        ...state,
        status: "done",
        submitted: action.payload,
        errorMessage: undefined,
      };
    case "submitError":
      return { ...state, status: "error", errorMessage: action.message };
    case "deadlinePassed":
      return { ...state, status: "idle", deadlinePassed: true };
    case "validation":
      return { ...state, validationMessage: action.message };
    case "resetForEdit":
      return {
        ...initialState(),
        name: action.from.name,
        attending: action.from.attending,
        guests: action.from.additionalGuests.map((v) => makeGuestEntry(v)),
      };
    case "rehydrate":
      return {
        ...state,
        status: "done",
        submitted: action.payload,
      };
    default:
      return state;
  }
}

function readStoredPayload(): RsvpPayload | undefined {
  try {
    const raw = localStorage.getItem(STORAGE_PAYLOAD);
    if (!raw) return undefined;
    const parsed = JSON.parse(raw) as RsvpPayload;
    if (
      parsed &&
      typeof parsed.name === "string" &&
      typeof parsed.attending === "boolean" &&
      Array.isArray(parsed.additionalGuests) &&
      typeof parsed.submittedAt === "string"
    ) {
      return parsed;
    }
  } catch {
    /* ignore */
  }
  return undefined;
}

export function RsvpForm() {
  const [state, dispatch] = useReducer(reducer, initialState());
  const [ctaHost, setCtaHost] = useState<HTMLElement | null>(null);
  const open = isRsvpOpen(new Date());

  // Bind portal target after Layout mounts.
  useEffect(() => {
    setCtaHost(document.getElementById("cta-slot"));
  }, []);

  // Restore prior submission so the success card persists across reloads.
  useEffect(() => {
    const stored = readStoredPayload();
    if (stored) dispatch({ type: "rehydrate", payload: stored });
  }, []);

  // Deadline-passed view: the deadline already elapsed AND the guest never
  // submitted from this browser. Submitted users still see their summary.
  if ((!open || state.deadlinePassed) && state.status !== "done") {
    return (
      <div className="notice">
        <h3 className="section__title" style={{ marginBottom: 8 }}>
          {t.rsvp.deadlinePassedTitle}
        </h3>
        <p style={{ margin: 0 }}>{t.rsvp.deadlinePassedBody}</p>
      </div>
    );
  }

  if (state.status === "done" && state.submitted) {
    return (
      <SuccessCard
        payload={state.submitted}
        onEdit={() => {
          try {
            localStorage.removeItem(STORAGE_AT);
            localStorage.removeItem(STORAGE_PAYLOAD);
          } catch {
            /* ignore */
          }
          dispatch({ type: "resetForEdit", from: state.submitted! });
        }}
      />
    );
  }

  const handleSubmit = async () => {
    const trimmedName = state.name.trim();
    if (!trimmedName) {
      dispatch({
        type: "validation",
        message: t.rsvp.errorNameRequired,
      });
      return;
    }
    const attending = state.attending === true; // null/false -> false
    const additionalGuests = state.guests
      .map((g) => g.value.trim())
      .filter((s) => s.length > 0);
    const payload: RsvpPayload = {
      name: trimmedName,
      attending,
      additionalGuests,
      submittedAt: new Date().toISOString(),
    };
    dispatch({ type: "submitStart" });
    try {
      await submitRsvp(payload);
      try {
        localStorage.setItem(STORAGE_AT, payload.submittedAt);
        localStorage.setItem(STORAGE_PAYLOAD, JSON.stringify(payload));
      } catch {
        /* ignore */
      }
      dispatch({ type: "submitOk", payload });
    } catch (err) {
      if (err instanceof RsvpError && err.code === "deadline_passed") {
        dispatch({ type: "deadlinePassed" });
        return;
      }
      dispatch({
        type: "submitError",
        message: t.rsvp.errorGeneric,
      });
    }
  };

  const buttonLabel =
    state.status === "submitting"
      ? t.rsvp.submitting
      : state.status === "error"
        ? t.rsvp.retry
        : t.rsvp.submit;

  const cta = (
    <button
      type="button"
      className="btn btn--filled btn--block"
      disabled={state.status === "submitting"}
      onClick={handleSubmit}
    >
      {buttonLabel}
    </button>
  );

  return (
    <>
      <form
        id="rsvp-form"
        className="rsvpForm"
        onSubmit={(e) => {
          e.preventDefault();
          void handleSubmit();
        }}
        noValidate
      >
        <label className="rsvpForm__field">
          <span className="caps rsvpForm__label">{t.rsvp.nameLabel}</span>
          <input
            type="text"
            inputMode="text"
            autoComplete="name"
            enterKeyHint="next"
            className="input"
            value={state.name}
            placeholder={t.rsvp.nameLabel}
            aria-label={t.rsvp.nameLabel}
            aria-invalid={state.validationMessage ? true : undefined}
            onChange={(e) =>
              dispatch({ type: "setName", value: e.target.value })
            }
          />
          {state.validationMessage ? (
            <span role="alert" className="rsvpForm__error">
              {state.validationMessage}
            </span>
          ) : null}
        </label>

        <fieldset className="rsvpForm__field rsvpForm__segmented">
          <legend className="caps rsvpForm__label">
            {t.rsvp.sectionTitle}
          </legend>
          <div className="segmented">
            <button
              type="button"
              className={
                "segmented__btn" +
                (state.attending === true ? " segmented__btn--on" : "")
              }
              aria-pressed={state.attending === true}
              onClick={() => dispatch({ type: "setAttending", value: true })}
            >
              {t.rsvp.attendingYes}
            </button>
            <button
              type="button"
              className={
                "segmented__btn" +
                (state.attending === false ? " segmented__btn--on" : "")
              }
              aria-pressed={state.attending === false}
              onClick={() => dispatch({ type: "setAttending", value: false })}
            >
              {t.rsvp.attendingNo}
            </button>
          </div>
        </fieldset>

        <GuestList
          guests={state.guests}
          onChange={(next) => dispatch({ type: "setGuests", value: next })}
        />

        {state.status === "error" && state.errorMessage ? (
          <p role="alert" className="rsvpForm__error">
            {state.errorMessage}
          </p>
        ) : null}
      </form>

      {ctaHost ? createPortal(cta, ctaHost) : null}
    </>
  );
}

function SuccessCard({
  payload,
  onEdit,
}: {
  payload: RsvpPayload;
  onEdit: () => void;
}) {
  return (
    <div className="notice rsvpSuccess">
      <h3 className="section__title" style={{ marginBottom: 8 }}>
        {t.rsvp.successTitle}
      </h3>
      <p>
        {payload.attending ? t.rsvp.successBodyYes : t.rsvp.successBodyNo}
      </p>
      <p className="caps rsvpSuccess__who">{payload.name}</p>
      {payload.additionalGuests.length > 0 ? (
        <ul className="rsvpSuccess__guests">
          {payload.additionalGuests.map((g, i) => (
            <li key={`${g}-${i}`}>{g}</li>
          ))}
        </ul>
      ) : null}
      <button type="button" className="btn btn--block" onClick={onEdit}>
        {t.rsvp.editAnswer}
      </button>
    </div>
  );
}
