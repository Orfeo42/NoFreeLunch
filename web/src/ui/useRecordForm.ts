import { useForm } from "@mantine/form";
import type { FormValidateInput, UseFormReturnType } from "@mantine/form";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import type { QueryKey, UseQueryResult } from "@tanstack/react-query";
import { useEffect, useEffectEvent, useRef } from "react";
import type { SubmitEvent } from "react";
import { ApiError } from "../api/client";
import { fieldErrors } from "../api/fieldErrors";
import type { FieldTexts } from "../api/fieldErrors";

type Versioned = { version: number };

export type RecordFormOptions<Values, Loaded> = {
  record: Loaded;
  query: UseQueryResult<Loaded>;
  queryKey: (record: Loaded) => QueryKey;
  toValues: (record: Loaded) => Values;
  send: (values: Values, version: number) => Promise<Loaded>;
  validate?: FormValidateInput<Values>;
  onSaved?: (saved: Loaded) => void;
  errorTexts?: FieldTexts;
};

export type RecordFormState<Values> = {
  form: UseFormReturnType<Values>;
  changed: boolean;
  saving: boolean;
  saved: boolean;
  superseded: Error | null;
  reloading: boolean;
  failure: Error | null;
  submit: (event: SubmitEvent<HTMLFormElement>) => void;
  discard: () => void;
  reload: () => Promise<boolean>;
};

export type RecordFormHandle<Values, Loaded> = RecordFormState<Values> & {
  adopt: (answer: Loaded) => Promise<void>;
};

const SUPERSEDING_CODES = ["outdated", "order_not_open", "invoice_not_draft"] as const;

const hasField = (values: object, path: string): boolean =>
  path
    .split(".")
    .reduce<unknown>(
      (node, key): unknown =>
        typeof node === "object" && node !== null ? Reflect.get(node, key) : undefined,
      values,
    ) !== undefined;

const leaves = (values: object, prefix = ""): [string, unknown][] =>
  Object.entries(values).flatMap(([key, value]: [string, unknown]): [string, unknown][] =>
    typeof value === "object" && value !== null && !Array.isArray(value)
      ? leaves(value, `${prefix}${key}.`)
      : [[`${prefix}${key}`, value]],
  );

const sameContent = (left: unknown, right: unknown): boolean =>
  JSON.stringify(left) === JSON.stringify(right);

const keepEdited = (
  target: object,
  source: object,
  edited: ReadonlySet<string>,
  prefix = "",
): void => {
  const entries: [string, unknown][] = Object.entries(source);
  for (const [key, value] of entries) {
    const path = `${prefix}${key}`;
    const nested: unknown = Reflect.get(target, key);
    if (edited.has(path)) {
      Reflect.set(target, key, value);
    } else if (
      typeof value === "object" &&
      value !== null &&
      typeof nested === "object" &&
      nested !== null
    ) {
      keepEdited(nested, value, edited, `${path}.`);
    }
  }
};

export const useRecordForm = <Values extends object, Loaded extends Versioned>({
  record,
  query,
  queryKey,
  toValues,
  send,
  validate,
  onSaved,
  errorTexts,
}: RecordFormOptions<Values, Loaded>): RecordFormHandle<Values, Loaded> => {
  const queryClient = useQueryClient();
  const form = useForm<Values>({ initialValues: toValues(record), validate });
  const version = useRef(record.version);
  const changed = form.isDirty();

  const take = (loaded: Loaded): void => {
    const baseline = new Map(leaves(form.getInitialValues()));
    if (leaves(toValues(loaded)).every(([path, value]) => sameContent(baseline.get(path), value))) {
      return;
    }
    const current = form.getValues();
    const before = leaves(current);
    const edited = new Set(before.map(([path]) => path).filter((path) => form.isDirty(path)));
    const merged = toValues(loaded);
    keepEdited(merged, current, edited);
    const values = new Map(before);
    const replaced = new Set(
      leaves(merged)
        .filter(([path, value]) => !sameContent(values.get(path), value))
        .map(([path]) => path),
    );
    if (replaced.size > 0) {
      const kept = Object.entries(form.errors).filter(
        ([path]) => ![...replaced].some((field) => path === field || path.startsWith(`${field}.`)),
      );
      form.setValues(merged);
      form.setErrors(Object.fromEntries(kept));
    }
    form.resetDirty(toValues(loaded));
  };

  const focusFirst = ([first]: string[]): void => {
    if (first !== undefined) {
      form.getInputNode(first)?.focus();
    }
  };

  const store = async (saved: Loaded): Promise<void> => {
    await queryClient.cancelQueries({ queryKey: queryKey(saved) });
    queryClient.setQueryData(queryKey(saved), saved);
  };

  const save = useMutation({
    mutationFn: (sent: { values: Values; version: number }) => send(sent.values, sent.version),
    onSuccess: async (answer, sent) => {
      await store(answer);
      form.resetDirty(sent.values);
      version.current = answer.version;
      take(answer);
    },
    onError: (error) => {
      const errors = fieldErrors(error, errorTexts);
      form.setErrors(errors);
      focusFirst(Object.keys(errors));
    },
  });

  const takeRefetched = useEffectEvent(take);
  useEffect(() => {
    takeRefetched(record);
  }, [record]);

  useEffect(() => {
    if (!changed) {
      version.current = Math.max(version.current, record.version);
    }
  }, [changed, record]);

  const forgetSaved = useEffectEvent(() => {
    if (save.isSuccess) {
      save.reset();
    }
  });
  useEffect(() => {
    if (changed) {
      forgetSaved();
    }
  }, [changed]);

  const code = save.error instanceof ApiError ? save.error.problem?.code : undefined;
  const superseded = SUPERSEDING_CODES.some((item) => item === code) ? save.error : null;
  const rejected = Object.keys(fieldErrors(save.error));
  const general =
    superseded === null &&
    (rejected.length === 0 ||
      rejected.some(
        (path) => save.variables !== undefined && !hasField(save.variables.values, path),
      ));

  return {
    form,
    changed,
    saving: save.isPending,
    saved: save.isSuccess && !changed,
    superseded,
    reloading: query.isFetching,
    failure: general ? save.error : null,
    submit: (event) => {
      form.onSubmit(
        () => {
          save.mutate(
            { values: form.getValues(), version: version.current },
            { onSuccess: onSaved },
          );
        },
        (errors) => {
          focusFirst(Object.keys(errors));
        },
      )(event);
    },
    adopt: async (answer) => {
      await store(answer);
      if (answer.version === version.current + 1) {
        version.current = answer.version;
      }
    },
    discard: () => {
      form.reset();
      save.reset();
    },
    reload: async () => {
      const { data, isError } = await query.refetch();
      if (data === undefined || isError) {
        return false;
      }
      form.resetDirty(toValues(data));
      form.reset();
      version.current = data.version;
      save.reset();
      return true;
    },
  };
};
