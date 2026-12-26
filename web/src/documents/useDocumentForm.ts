import type { UseFormReturnType } from "@mantine/form";
import { useCallback, useEffect, useEffectEvent, useState } from "react";
import { useRecordForm } from "../ui/useRecordForm";
import type { RecordFormHandle, RecordFormOptions } from "../ui/useRecordForm";
import { blankLine } from "./documentLine";
import type { LineValues } from "./documentLine";

const DRAFT_SHAPE = { lines: [blankLine([], "shape")] };

type Options<Values, Loaded> = Omit<RecordFormOptions<Values, Loaded>, "toValues"> & {
  toValues: (record: Loaded, keys: ReadonlyMap<number, string>) => Values;
};

type DocumentFormHandle<Values, Loaded> = RecordFormHandle<Values, Loaded> & {
  changeLine: (index: number, patch: Partial<LineValues>) => void;
  addLine: (line: LineValues) => void;
  removeLine: (index: number) => void;
};

export const useDocumentForm = <
  Values extends { lines: LineValues[] },
  Loaded extends { version: number; lines: { id: number }[] },
>({
  toValues,
  send,
  ...options
}: Options<Values, Loaded>): DocumentFormHandle<Values, Loaded> => {
  const [keys] = useState(() => new Map<number, string>());
  const state = useRecordForm<Values, Loaded>({
    ...options,
    draftShape: DRAFT_SHAPE,
    toValues: (record) => toValues(record, keys),
    send: async (values, version) => {
      const answer = await send(values, version);
      values.lines.forEach((line, index) => {
        const stored = answer.lines[index];
        if (stored !== undefined) {
          keys.set(stored.id, line.key);
        }
      });
      return answer;
    },
  });
  const lined: UseFormReturnType<{ lines: LineValues[] }> = state.form;
  const { setFieldValue, insertListItem, removeListItem, clearFieldError, getValues, setValues } =
    lined;

  const giveStoredIds = useEffectEvent(() => {
    const ids = new Map([...keys].map(([id, key]) => [key, id]));
    const { lines } = getValues();
    const filled = lines.map((line) =>
      line.id === null ? { ...line, id: ids.get(line.key) ?? null } : line,
    );
    if (filled.some((line, index) => line.id !== lines[index]?.id)) {
      setValues({ lines: filled });
    }
  });
  useEffect(() => {
    giveStoredIds();
  }, [options.record]);

  const changeLine = useCallback(
    (index: number, patch: Partial<LineValues>): void => {
      for (const [field, value] of Object.entries(patch)) {
        setFieldValue(`lines.${String(index)}.${field}`, value);
      }
    },
    [setFieldValue],
  );
  const addLine = useCallback(
    (line: LineValues): void => {
      clearFieldError("lines");
      insertListItem("lines", line);
    },
    [insertListItem, clearFieldError],
  );
  const removeLine = useCallback(
    (index: number): void => {
      clearFieldError("lines");
      removeListItem("lines", index);
    },
    [removeListItem, clearFieldError],
  );

  return { ...state, changeLine, addLine, removeLine };
};
