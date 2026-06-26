// Single source of Croatian copy for the app. Keep `as const` so consumers
// get full autocomplete; tracks F/G/H must not invent new strings here without
// coordinating.

export const t = {
  app: {
    title: "Majda i Petar — 04.09.2026.",
    coupleNames: "Majda ♡ Petar",
    dateLong: "04. rujna 2026.",
    dateShort: "04.09.2026.",
    ceremony: "17:00 — Obred vjenčanja, Crkva Sv. Klare",
    dinner: "19:00 — Svečana večera, Restoran Lido",
    welcome: "Veselimo se Vašem dolasku!",
    contactPetar: "Petar 091 250 13 89",
    contactMajda: "Majda 098 195 73 84",
  },
  invitation: {
    scrollHint: "Otvori pozivnicu",
    inviteLine: "Pozivamo vas na naše vjenčanje",
    date: "04. rujna 2026.",
    ceremonyTime: "u 17:00 sati obred vjenčanja",
    ceremonyPlace: "Crkva Sv. Klare",
    dinnerTime: "u 19:00 sati svečana večera",
    dinnerPlace: "Restoran Lido",
    welcome: "Veselimo se Vašem dolasku!",
    confirmBy: "Molimo vas da potvrdite svoj dolazak do 16.08.2026.",
    contactMajda: "Majda: 098 195 73 84",
    contactPetar: "Petar: 091 250 13 89",
    // E.164 dial strings for tel: links (drop the leading 0, prefix +385).
    telMajda: "+385981957384",
    telPetar: "+385912501389",
    rsvpCta: "Potvrdi dolazak",
    close: "Zatvori",
  },
  rsvp: {
    sectionTitle: "Potvrda dolaska",
    nameLabel: "Ime i prezime",
    attendingYes: "Dolazim",
    attendingNo: "Ne dolazim",
    additionalGuestsLabel: "Dodatni gosti",
    addGuest: "Dodaj još jednog gosta",
    removeGuest: "Ukloni",
    submit: "Pošalji",
    submitting: "Šalje se…",
    successTitle: "Hvala!",
    successBodyYes: "Vaša potvrda dolaska je zabilježena. Veselimo se susretu!",
    successBodyNo: "Hvala na odgovoru. Žao nam je što nećete biti s nama.",
    editAnswer: "Promijeni odgovor",
    retry: "Pokušaj ponovno",
    deadlinePassedTitle: "Rok je istekao",
    deadlinePassedBody: "Rok za prijavu je istekao 16.08.2026.",
    errorGeneric: "Nešto je pošlo po zlu. Pokušajte ponovno.",
    errorNameRequired: "Molimo unesite ime i prezime.",
  },
  photo: {
    sectionTitle: "Fotografije",
    signInPrompt: "Prijavite se Google računom za otpremanje fotografija.",
    signedInAs: (email: string) => `Prijavljeni ste kao ${email}`,
    signOut: "Odjava",
    addFromGallery: "Dodaj fotografije",
    takePhoto: "Snimi fotografiju",
    uploadAll: "Otpremi",
    uploading: "Otpremanje…",
    queued: "U redu",
    done: "Gotovo",
    failed: "Neuspjelo",
    retry: "Ponovi",
    uploadClosedTitle: "Otpremanje je završeno",
    uploadClosedBody: "Hvala što ste podijelili svoje fotografije s nama.",
    errAuth: "Prijavite se ponovno.",
    errNetwork: "Greška u mreži. Pokušajte ponovno.",
    errUnsupported: "Format nije podržan.",
    errUploadClosed: "Otpremanje je trenutno zatvoreno.",
    errTooLarge: "Datoteka je prevelika (maks. 50 MB).",
    alreadyUploaded: "Već otpremljeno",
  },
  errors: {
    unauthorized: "Potrebna je prijava.",
    network: "Nema veze s poslužiteljem. Provjerite internet i pokušajte ponovno.",
    tooLarge: "Datoteka je prevelika.",
  },
} as const;

// Convenience: invoke a string-or-template entry uniformly.
export function tFn<T extends string | ((arg: string) => string)>(
  entry: T,
  arg?: string,
): string {
  if (typeof entry === "function") {
    return (entry as (a: string) => string)(arg ?? "");
  }
  return entry as string;
}
