import { TextInput } from "@mantine/core";
import { useQuery } from "@tanstack/react-query";
import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { StrictMode } from "react";
import type { JSX } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { api, ApiError } from "../api/client";
import { UNAUTHORIZED } from "../api/session";
import { RecordForm } from "./RecordForm";
import { testRender } from "./testRender";
import { useRecordForm } from "./useRecordForm";

type Item = { code: string; version: number; id?: number };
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

const DRAFT = "nofreelunch:draft:/:record:";

const Refetching = (): JSX.Element | null => {
  const query = useQuery({ queryKey: KEY, queryFn: load });
  return query.data === undefined ? null : (
    <>
      <button type="button" onClick={() => void query.refetch()}>
        Aggiorna
      </button>
      <p>versione {query.data.version}</p>
      <Form item={query.data} query={query} />
    </>
  );
};

const store = (draft: unknown): void => {
  window.sessionStorage.setItem(DRAFT, JSON.stringify(draft));
};

describe("RecordForm drafts", () => {
  beforeEach(() => {
    window.sessionStorage.clear();
    server.item = { code: "abc", version: 1 };
    server.loadFails = false;
    server.saveError = null;
    server.sent = [];
  });

  it("shows a stored draft as unsaved edits, once, and submits nothing", async () => {
    store({ values: { code: "xyz" }, version: 1 });
    testRender(
      <StrictMode>
        <Harness />
      </StrictMode>,
    );

    expect(await screen.findByRole("textbox")).toHaveValue("xyz");
    expect(screen.getByRole("button", { name: "Annulla modifiche" })).toBeEnabled();
    expect(window.sessionStorage.getItem(DRAFT)).toBeNull();
    expect(server.sent).toEqual([]);
  });

  it("restores the draft of a new record with its version", async () => {
    const user = userEvent.setup();
    server.item = { code: "", version: 0 };
    store({ values: { code: "nuovo" }, version: 0 });
    testRender(<Harness />);

    expect(await screen.findByRole("textbox")).toHaveValue("nuovo");
    await user.type(field(), "{Enter}");

    await waitFor(() => {
      expect(server.sent).toEqual([{ values: { code: "nuovo" }, version: 0 }]);
    });
  });

  it("keeps the restored edits and version through a refetch", async () => {
    const user = userEvent.setup();
    store({ values: { code: "xyz" }, version: 1 });
    testRender(<Refetching />);
    await screen.findByRole("textbox");
    server.item = { code: "altro", version: 2 };

    await user.click(screen.getByRole("button", { name: "Aggiorna" }));
    await screen.findByText("versione 2");
    expect(field()).toHaveValue("xyz");
    await user.type(field(), "{Enter}");

    await waitFor(() => {
      expect(server.sent).toEqual([{ values: { code: "xyz" }, version: 1 }]);
    });
  });

  it("sends the version of the draft when the record is newer", async () => {
    const user = userEvent.setup();
    server.item = { code: "altro", version: 2 };
    server.saveError = outdated();
    store({ values: { code: "xyz" }, version: 1 });
    testRender(
      <StrictMode>
        <Harness />
      </StrictMode>,
    );

    await user.type(await screen.findByRole("textbox"), "{Enter}");

    expect(await screen.findByRole("alert")).toBeInTheDocument();
    expect(server.sent).toEqual([{ values: { code: "xyz" }, version: 1 }]);
  });

  it("keeps the version of the record when the stored values equal it", async () => {
    const user = userEvent.setup();
    server.item = { code: "abc", version: 2 };
    store({ values: { code: "abc" }, version: 1 });
    testRender(<Harness />);

    await user.type(await screen.findByRole("textbox"), "d{Enter}");

    await waitFor(() => {
      expect(server.sent).toEqual([{ values: { code: "abcd" }, version: 2 }]);
    });
  });

  it.each([
    "not json",
    "null",
    JSON.stringify({ values: { code: 3 }, version: 1 }),
    JSON.stringify({ values: { code: "x", extra: "y" }, version: 1 }),
    JSON.stringify({ values: { code: "x" } }),
  ])("drops the stored data %s", async (text) => {
    window.sessionStorage.setItem(DRAFT, text);
    testRender(<Harness />);

    expect(await screen.findByRole("textbox")).toHaveValue("abc");
    expect(window.sessionStorage.getItem(DRAFT)).toBeNull();
  });
});

describe("RecordForm at session end", () => {
  const reload = vi.fn<() => void>();

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  const Unkept = ({ item }: { item: Item }): JSX.Element => {
    const query = useQuery({ queryKey: KEY, queryFn: load });
    const state = useRecordForm<Values, Item>({
      record: item,
      query,
      queryKey: () => KEY,
      toValues,
      send,
      keepsDraft: false,
    });
    return (
      <RecordForm state={state} label="Prova">
        <TextInput {...state.form.getInputProps("code")} label="Senza bozza" />
      </RecordForm>
    );
  };

  it("stores the unsaved edits and does not warn about leaving", async () => {
    window.sessionStorage.clear();
    server.item = { code: "abc", version: 1 };
    const user = userEvent.setup();
    testRender(
      <>
        <Harness />
        <Unkept item={{ code: "no", version: 1, id: 9 }} />
      </>,
    );
    await user.type(screen.getByRole("textbox", { name: "Senza bozza" }), "t");
    await screen.findByRole("textbox", { name: "Codice" });
    await user.type(field(), "d");
    expect(window.sessionStorage).toHaveLength(0);
    expect(fireEvent(window, new Event("beforeunload", { cancelable: true }))).toBe(false);
    vi.stubGlobal("location", {
      origin: window.location.origin,
      pathname: "/",
      search: "",
      reload,
    });
    vi.mocked(fetch).mockImplementation(() =>
      Promise.resolve(new Response(null, { status: UNAUTHORIZED })),
    );

    void api.GET("/api/v1/version");

    await waitFor(() => {
      expect(reload).toHaveBeenCalledTimes(1);
    });
    expect(JSON.parse(window.sessionStorage.getItem(DRAFT) ?? "null")).toEqual({
      values: { code: "abcd" },
      version: 1,
    });
    expect(window.sessionStorage).toHaveLength(2);
    expect(fireEvent(window, new Event("beforeunload", { cancelable: true }))).toBe(true);
  });
});
