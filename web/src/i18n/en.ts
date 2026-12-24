import type { italian } from "./it";

export const english: typeof italian = {
  common: {
    loading: "Loading",
    retry: "Retry",
    reload: "Reload",
    cancel: "Cancel",
    close: "Close",
  },
  shell: {
    navigation: "Sections",
    toggleNavigation: "Open or close the menu",
    skipToContent: "Skip to content",
    version: "Version {{version}}",
  },
  sections: {
    home: "Home",
  },
  colorScheme: {
    label: "Colour scheme",
    auto: "System",
    light: "Light",
    dark: "Dark",
  },
  home: {
    title: "Home",
    text: "The application is being built.",
  },
  notFound: {
    title: "Page not found",
    text: "The requested address does not exist.",
    link: "Back to home",
  },
  pageError: {
    title: "This page could not be loaded",
    text: "Reload to get the current version of the application.",
  },
  errorState: {
    title: "Something went wrong",
  },
  queryState: {
    stale: "Data is out of date",
  },
  table: {
    range: "{{from}} - {{to}} of {{total}}",
    previousPage: "Previous page",
    nextPage: "Next page",
    page: "Page {{page}}",
    notSorted: "Not sorted",
    ascending: "Sorted ascending",
    descending: "Sorted descending",
    actions: "Actions",
    openRow: "Open row {{row}}",
  },
  apiError: {
    unreachable: "The server cannot be reached.",
    generic: "An unexpected error occurred.",
  },
  errors: {
    bad_request: "The request is not valid.",
    conflict: "The data conflicts with existing data.",
    forbidden: "You are not allowed to do this.",
    internal_error: "Internal server error.",
    not_acceptable: "The requested format is not available.",
    not_found: "The requested item does not exist.",
    payload_too_large: "The data sent is too large.",
    request_timeout: "The request took too long.",
    unauthorized: "Access is not authorised.",
    unsupported_media_type: "The format sent is not supported.",
    validation_failed: "Some of the data is not valid.",
  },
};
