import { useCallback, useEffect, useRef, useState } from "react";
import type { RefObject } from "react";

export const ROW_FOCUS_ATTRIBUTE = "data-record";

type RowFocus = {
  fallback: RefObject<HTMLButtonElement | null>;
  focusRow: (id: number | null) => void;
};

export const useRowFocus = (): RowFocus => {
  const [focused, setFocused] = useState<{ id: number | null } | null>(null);
  const fallback = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    if (focused === null || document.activeElement?.closest('[role="dialog"]')) {
      return;
    }
    const inRow =
      focused.id === null
        ? null
        : document.querySelector<HTMLButtonElement>(
            `[${ROW_FOCUS_ATTRIBUTE}="${String(focused.id)}"] button`,
          );
    (inRow ?? fallback.current)?.focus();
  }, [focused]);

  const focusRow = useCallback((id: number | null): void => {
    setFocused({ id });
  }, []);

  return { fallback, focusRow };
};
