import { useEffect, useRef } from "react";

const PROBE_PATH = "/oauth2/auth";
export const UNAUTHORIZED = 401;
const RELOAD_KEY = "nofreelunch:session-reload";
const DRAFT_PREFIX = "nofreelunch:draft:";
const RELOAD_INTERVAL_MS = 10_000;

type Editor = {
  name: string;
  read: () => object | undefined;
};

const editors = new Set<Editor>();
let ending: Promise<boolean> | null = null;
let kept = false;

const draftKey = (name: string): string =>
  `${DRAFT_PREFIX}${window.location.pathname}${window.location.search}:${name}`;

const reloadedRecently = (): boolean => {
  try {
    const last = window.sessionStorage.getItem(RELOAD_KEY);
    return last !== null && Date.now() - Number(last) < RELOAD_INTERVAL_MS;
  } catch {
    return false;
  }
};

const keepDrafts = (): boolean => {
  let complete = true;
  for (const { name, read } of editors) {
    try {
      const draft = read();
      if (draft !== undefined) {
        window.sessionStorage.setItem(draftKey(name), JSON.stringify(draft));
      }
    } catch {
      complete = false;
    }
  }
  return complete;
};

const leaveIfEnded = async (): Promise<boolean> => {
  if (document.visibilityState === "hidden") {
    await new Promise((resolve) => {
      document.addEventListener("visibilitychange", resolve, { once: true });
    });
  }
  const status = await fetch(PROBE_PATH, { cache: "no-store" }).then(
    (response) => response.status,
    () => null,
  );
  if (status !== UNAUTHORIZED || reloadedRecently()) {
    ending = null;
    return false;
  }
  kept = keepDrafts();
  try {
    window.sessionStorage.setItem(RELOAD_KEY, String(Date.now()));
  } catch {
    kept = false;
  }
  if (kept) {
    window.addEventListener("pagehide", keepDrafts, { once: true });
  }
  window.location.reload();
  if (!kept) {
    ending = null;
  }
  return kept;
};

export const sessionEnded = (): Promise<boolean> => {
  ending ??= leaveIfEnded();
  return ending;
};

export const draftsKept = (): boolean => kept;

const takeDraft = (name: string): unknown => {
  try {
    const key = draftKey(name);
    const text = window.sessionStorage.getItem(key);
    if (text === null) {
      return undefined;
    }
    window.sessionStorage.removeItem(key);
    const stored: unknown = JSON.parse(text);
    return stored;
  } catch {
    return undefined;
  }
};

export const useSessionDraft = (
  name: string,
  read: () => object | undefined,
  restore: (stored: unknown) => void,
): void => {
  const latest = useRef({ read, restore });
  useEffect(() => {
    latest.current = { read, restore };
  });
  useEffect(() => {
    const editor = { name, read: () => latest.current.read() };
    editors.add(editor);
    const stored = takeDraft(name);
    if (stored !== undefined) {
      latest.current.restore(stored);
    }
    return () => {
      editors.delete(editor);
    };
  }, [name]);
};
