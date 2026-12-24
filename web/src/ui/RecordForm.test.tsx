import { TextInput } from "@mantine/core";
import { useQuery } from "@tanstack/react-query";
import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { JSX } from "react";
import { beforeEach, describe, expect, it } from "vitest";
import { ApiError } from "../api/client";
import { RecordForm } from "./RecordForm";
import { testRender } from "./testRender";
import { useRecordForm } from "./useRecordForm";

type Item = { code: string; version: number };
type Values = { code: string };

const CONFLICT = 409;
const KEY = ["item"] as const;

const server = {
  item: { code: "abc", version: 1 },
  loadFails: false,
  saveError: null as ApiError | null,
  sent: [] as { values: Values; version: number }[],
};

const load = (): Promise<Item> =>
  server.loadFails
    ? Promise.reject(new ApiError(CONFLICT, null))
    : Promise.resolve({ ...server.item });

const toValues = (item: Item): Values => ({ code: item.code });

const send = (values: Values, version: number): Promise<Item> => {
  server.sent.push({ values, version });
  if (server.saveError !== null) {
    return Promise.reject(server.saveError);
  }
  return Promise.resolve({ ...server.item });
};

const outdated = (): ApiError =>
  new ApiError(CONFLICT, { title: "x", status: CONFLICT, code: "outdated" });

const Form = ({ item, query }: { item: Item; query: ReturnType<typeof useQuery<Item>> }) => {
  const state = useRecordForm<Values, Item>({
    record: item,
    query,
    queryKey: () => KEY,
    toValues,
    send,
  });

  return (
    <RecordForm state={state} label="Prova">
      <TextInput {...state.form.getInputProps("code")} label="Codice" />
    </RecordForm>
  );
};

const Harness = (): JSX.Element | null => {
  const query = useQuery({ queryKey: KEY, queryFn: load });
  return query.data === undefined ? null : <Form item={query.data} query={query} />;
};

const field = (): HTMLElement => screen.getByRole("textbox", { name: "Codice" });

describe("RecordForm", () => {
  beforeEach(() => {
    server.item = { code: "abc", version: 1 };
    server.loadFails = false;
    server.saveError = null;
    server.sent = [];
  });

  it("replaces the typed text with the saved one even when the record did not change", async () => {
    const user = userEvent.setup();
    testRender(<Harness />);
    await screen.findByRole("textbox");

    await user.clear(field());
    await user.type(field(), "ABC{Enter}");

    await waitFor(() => {
      expect(field()).toHaveValue("abc");
    });
    expect(server.sent).toEqual([{ values: { code: "ABC" }, version: 1 }]);
    expect(screen.getByRole("status")).toHaveTextContent("Salvato");
  });

  it("keeps the input and the message when reloading fails", async () => {
    const user = userEvent.setup();
    server.saveError = outdated();
    testRender(<Harness />);
    await screen.findByRole("textbox");
    await user.type(field(), "d{Enter}");
    await screen.findByRole("alert");
    server.loadFails = true;

    await user.click(screen.getByRole("button", { name: "Ricarica" }));
    await user.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Ricarica" }));

    await waitFor(() => {
      expect(screen.getByRole("button", { name: "Ricarica" })).not.toHaveAttribute("data-loading");
    });
    expect(field()).toHaveValue("abcd");
    expect(screen.getByRole("alert")).toBeInTheDocument();
  });
});
