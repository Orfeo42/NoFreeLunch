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
    customers: "Clienti",
    products: "Prodotti",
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
    tabsLabel: "Schede delle impostazioni",
    tabs: {
      general: "Generali",
      company: "Azienda",
      vatRates: "Aliquote IVA",
    },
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
  list: {
    status: "Stato",
    active: "Attivi",
    archived: "Archiviati",
    all: "Tutti",
    noMatchTitle: "Nessun risultato",
    noMatchText: "Nulla corrisponde alla ricerca e al filtro scelti.",
    clear: "Azzera ricerca e filtro",
  },
  archive: {
    archive: "Archivia",
    restore: "Ripristina",
    badge: "Archiviato",
    blocked: "Prima salva o annulla le modifiche.",
  },
  customersPage: {
    title: "Clienti",
    newCustomer: "Nuovo cliente",
    search: "Cerca per nome o partita IVA",
    name: "Nome",
    vatNumber: "Partita IVA",
    city: "Città",
    email: "Email",
    phone: "Telefono",
    emptyTitle: "Nessun cliente attivo",
    emptyText: "I clienti che crei compaiono qui.",
    formLabel: "Scheda cliente",
    data: "Dati",
    kind: "Tipo",
    business: "Azienda",
    person: "Persona",
    businessName: "Ragione sociale",
    personName: "Nome e cognome",
    taxCode: "Codice fiscale",
    address: "Indirizzo",
    contacts: "Contatti",
    payment: "Pagamento",
    terms: "Giorni di pagamento",
    termsHelp: "Se vuoto vale il valore predefinito delle impostazioni.",
    termsDefault_one: "Se vuoto vale il valore predefinito delle impostazioni: {{count}} giorno.",
    termsDefault_other: "Se vuoto vale il valore predefinito delle impostazioni: {{count}} giorni.",
    days_one: "giorno",
    days_other: "giorni",
    notes: "Note",
    notFoundTitle: "Cliente non trovato",
    notFoundText: "Nessun cliente corrisponde a questo indirizzo.",
    backToList: "Torna all'elenco",
    archiveTitle: "Archiviare il cliente?",
    archiveMessage:
      "Non si potrà sceglierlo per nuovi documenti. Lo storico resta e puoi ripristinarlo.",
  },
  productsPage: {
    title: "Prodotti",
    newProduct: "Nuovo prodotto",
    search: "Cerca per codice, nome o descrizione",
    code: "Codice",
    name: "Nome",
    kind: "Tipo",
    goods: "Bene",
    service: "Servizio",
    unit: "Unità di misura",
    unitShort: "Unità",
    netUnitPrice: "Prezzo unitario netto",
    price: "Prezzo netto",
    vatRate: "Aliquota IVA",
    vat: "IVA",
    rateOption: "{{percentage}} - {{description}}",
    archivedRateOption: "{{percentage}} - {{description}} (archiviata)",
    noActiveRates: "Non ci sono aliquote IVA attive.",
    manageRates: "Gestisci le aliquote nelle impostazioni",
    emptyTitle: "Nessun prodotto attivo",
    emptyText: "I prodotti e i servizi che crei compaiono qui.",
    formLabel: "Scheda prodotto",
    data: "Dati",
    description: "Descrizione",
    trackStock: "Gestisci il magazzino",
    pricing: "Prezzo",
    notFoundTitle: "Prodotto non trovato",
    notFoundText: "Nessun prodotto corrisponde a questo indirizzo.",
    backToList: "Torna all'elenco",
    archiveTitle: "Archiviare il prodotto?",
    archiveMessage:
      "Non si potrà sceglierlo per nuovi documenti. Lo storico resta e puoi ripristinarlo.",
  },
  companyPage: {
    formLabel: "Profilo aziendale",
    data: "Dati aziendali",
    name: "Nome o ragione sociale",
    vatNumber: "Partita IVA",
    taxCode: "Codice fiscale",
    address: "Indirizzo",
    contacts: "Contatti",
    email: "Email",
    certifiedEmail: "PEC",
    phone: "Telefono",
    website: "Sito web",
    bank: "Banca",
    bankName: "Nome della banca",
    iban: "IBAN",
    logo: "Logo",
    logoAlt: "Logo aziendale",
    noLogo: "Nessun logo",
    logoDamaged: "Il logo non si può mostrare: il file potrebbe essere danneggiato.",
    logoHelp: "PNG o JPEG, al massimo 1 MB, al massimo 2000 x 2000 pixel.",
    uploadLogo: "Carica logo",
    replaceLogo: "Sostituisci logo",
    removeLogo: "Rimuovi logo",
    removeLogoTitle: "Rimuovere il logo?",
    removeLogoMessage: "Il logo non comparirà più sui documenti.",
    wrongType: "Scegli un file PNG o JPEG.",
    tooLarge: "Il file supera 1 MB.",
  },
  vatRatesPage: {
    add: "Nuova aliquota",
    createTitle: "Nuova aliquota",
    editTitle: "Modifica aliquota",
    percentage: "Percentuale",
    description: "Descrizione",
    exemptionReason: "Motivo dell'esenzione",
    status: "Stato",
    active: "Attiva",
    archived: "Archiviata",
    filterLabel: "Aliquote da mostrare",
    filterActive: "Attive",
    filterArchived: "Archiviate",
    filterAll: "Tutte",
    empty: "Nessuna aliquota",
    edit: "Modifica",
    editOf: "Modifica: {{description}}",
    archive: "Archivia",
    archiveOf: "Archivia: {{description}}",
    archiveTitle: "Archiviare l'aliquota?",
    archiveMessage: "«{{description}}» non si potrà più scegliere per i nuovi prodotti.",
    restore: "Ripristina",
    restoreOf: "Ripristina: {{description}}",
    closeMessage: "Se chiudi, le modifiche vanno perse.",
    percentageInUse:
      "Aliquota già usata: la percentuale non si può cambiare. Archiviala e creane una nuova.",
  },
  address: {
    street: "Via e numero civico",
    postalCode: "CAP",
    city: "Città",
    province: "Provincia",
    country: "Paese",
  },
  recordForm: {
    reloadTitle: "Ricaricare i dati?",
    reloadMessage: "Le modifiche non salvate vanno perse.",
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
    outdated:
      "I dati sono stati modificati nel frattempo da un'altra finestra o persona. Ricarica per vedere la versione attuale.",
    payload_too_large: "I dati inviati sono troppo grandi.",
    request_timeout: "La richiesta ha impiegato troppo tempo.",
    unauthorized: "Accesso non autorizzato.",
    unsupported_media_type: "Il formato inviato non è supportato.",
    vat_number_in_use: "Un altro cliente attivo ha la stessa partita IVA.",
    validation_failed: "Alcuni dati non sono validi.",
  } satisfies Record<ProblemCode, string>,
  decimalInput: {
    ambiguous: "Non è chiaro se sono migliaia o decimali: scrivi {{whole}} oppure {{decimal}}.",
  },
  fieldErrors: {
    already_used: "Valore già usato.",
    in_use: "Valore in uso: non si può modificare.",
    invalid: "Valore non valido.",
    out_of_range: "Valore fuori dai limiti ammessi.",
    required: "Campo obbligatorio.",
    too_long: "Il testo è troppo lungo.",
    wrong_check_digit:
      "Il codice di controllo non corrisponde: verifica di averlo scritto correttamente.",
  } satisfies Record<FieldCode, string>,
};
