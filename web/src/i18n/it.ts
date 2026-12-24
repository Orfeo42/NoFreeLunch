import type { components } from "../api/schema";

type ProblemCode = components["schemas"]["Problem"]["code"];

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
};
