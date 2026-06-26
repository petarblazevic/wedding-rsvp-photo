import { t } from "../i18n";

export type GuestEntry = { id: string; value: string };

type GuestListProps = {
  guests: GuestEntry[];
  onChange: (next: GuestEntry[]) => void;
};

function newId(): string {
  if (typeof crypto !== "undefined" && "randomUUID" in crypto) {
    return crypto.randomUUID();
  }
  return `g-${Math.random().toString(36).slice(2)}-${Date.now()}`;
}

export function GuestList({ guests, onChange }: GuestListProps) {
  const updateAt = (id: string, value: string) => {
    onChange(guests.map((g) => (g.id === id ? { ...g, value } : g)));
  };

  const removeAt = (id: string) => {
    onChange(guests.filter((g) => g.id !== id));
  };

  const add = () => {
    onChange([...guests, { id: newId(), value: "" }]);
  };

  return (
    <div className="guestList">
      <p className="caps guestList__label">{t.rsvp.additionalGuestsLabel}</p>

      {guests.map((g, i) => (
        <div key={g.id} className="guestRow">
          <input
            type="text"
            inputMode="text"
            autoComplete="name"
            enterKeyHint={i === guests.length - 1 ? "done" : "next"}
            className="input guestRow__input"
            value={g.value}
            placeholder={t.rsvp.nameLabel}
            aria-label={t.rsvp.nameLabel}
            onChange={(e) => updateAt(g.id, e.target.value)}
          />
          <button
            type="button"
            className="guestRow__remove"
            aria-label={t.rsvp.removeGuest}
            onClick={() => removeAt(g.id)}
          >
            <span aria-hidden="true">×</span>
          </button>
        </div>
      ))}

      <button
        type="button"
        className="btn btn--block guestList__add"
        onClick={add}
      >
        + {t.rsvp.addGuest}
      </button>
    </div>
  );
}

export function makeGuestEntry(value = ""): GuestEntry {
  return { id: newId(), value };
}
