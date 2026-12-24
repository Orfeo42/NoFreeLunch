import type { components } from "../api/schema";

type ProblemCode = components["schemas"]["Problem"]["code"];
type FieldCode = components["schemas"]["FieldError"]["code"];
type SettingKey = components["schemas"]["SettingKey"];
type SettingSection = components["schemas"]["Setting"]["section"];

type SettingKinds = {
  payment_terms_days: "integer";
};

type PlainText = {
  name: string;
  description: string;
};

type NumberText = PlainText & {
  unit: { one: string; other: string };
};

type SettingTexts = {
  [K in SettingKey]: SettingKinds[K] extends "integer" ? NumberText : PlainText;
};

export const italian = {
  common: {
    loading: "Caricamento in corso",
    retry: "Riprova",
    reload: "Ricarica",
    cancel: "Annulla",
    close: "Chiudi",
  },
  shell: {
    navigation: "Sezioni",
    toggleNavigation: "Apri o chiudi il menu",
    skipToContent: "Vai al contenuto",
    version: "Versione {{version}}",
  },
  sections: {
    home: "Home",
    settings: "Impostazioni",
  },
  colorScheme: {
    label: "Tema",
    auto: "Sistema",
    light: "Chiaro",
    dark: "Scuro",
  },
  home: {
    title: "Home",
    text: "L'applicazione è in costruzione.",
  },
  notFound: {
    title: "Pagina non trovata",
    text: "L'indirizzo richiesto non esiste.",
    link: "Torna alla home",
  },
  pageError: {
    title: "Impossibile caricare la pagina",
    text: "Ricarica per avere la versione aggiornata dell'applicazione.",
  },
  errorState: {
    title: "Qualcosa è andato storto",
  },
  queryState: {
    stale: "Dati non aggiornati",
  },
  table: {
    range: "{{from}} - {{to}} di {{total}}",
    previousPage: "Pagina precedente",
    nextPage: "Pagina successiva",
    page: "Pagina {{page}}",
    notSorted: "Non ordinata",
    ascending: "Ordine crescente",
    descending: "Ordine decrescente",
    actions: "Azioni",
    openRow: "Apri la riga {{row}}",
  },
  form: {
    save: "Salva",
    discard: "Annulla modifiche",
    saved: "Salvato",
  },
  unsavedGuard: {
    title: "Modifiche non salvate",
    message: "Se lasci la pagina le modifiche vanno perse.",
    stay: "Resta",
    discard: "Abbandona modifiche",
  },
  settingsPage: {
    title: "Impostazioni",
    defaultValue: "Predefinito: {{value}}",
    restoreDefault: "Ripristina predefinito",
    restoreDefaultOf: "Ripristina predefinito: {{name}}",
    rangeBetween: "Valori ammessi: da {{minimum}} a {{maximum}}.",
    rangeFrom: "Valore minimo: {{minimum}}.",
    rangeUpTo: "Valore massimo: {{maximum}}.",
    enabled: "Attivo",
    disabled: "Non attivo",
    history: "Cronologia modifiche",
    noChanges: "Nessuna modifica",
    changedAt: "Data e ora",
    setting: "Impostazione",
    oldValue: "Valore precedente",
    newValue: "Nuovo valore",
  },
  settingSections: {
    invoices: "Fatture",
  } satisfies Record<SettingSection, string>,
  settings: {
    payment_terms_days: {
      name: "Giorni di pagamento",
      description:
        "Giorni dopo la data della fattura entro cui è atteso il pagamento. Si usa quando il cliente non ha termini propri.",
      unit: { one: "giorno", other: "giorni" },
    },
  } satisfies SettingTexts,
  apiError: {
    unreachable: "Il server non è raggiungibile.",
    generic: "Si è verificato un errore imprevisto.",
  },
  errors: {
    bad_request: "La richiesta non è valida.",
    conflict: "I dati sono in conflitto con quelli esistenti.",
    forbidden: "Non hai il permesso per questa operazione.",
    internal_error: "Errore interno del server.",
    not_acceptable: "Il formato richiesto non è disponibile.",
    not_found: "L'elemento richiesto non esiste.",
    payload_too_large: "I dati inviati sono troppo grandi.",
    request_timeout: "La richiesta ha impiegato troppo tempo.",
    unauthorized: "Accesso non autorizzato.",
    unsupported_media_type: "Il formato inviato non è supportato.",
    validation_failed: "Alcuni dati non sono validi.",
  } satisfies Record<ProblemCode, string>,
  fieldErrors: {
    invalid: "Valore non valido.",
    out_of_range: "Valore fuori dai limiti ammessi.",
    required: "Campo obbligatorio.",
  } satisfies Record<FieldCode, string>,
};
