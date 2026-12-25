import { useForm } from "@mantine/form";
import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import type { JSX } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { components } from "../api/schema";
import { NEW_CUSTOMER } from "../customers/customer";
import type { Customer } from "../customers/customer";
import { NEW_PRODUCT } from "../products/product";
import type { Product } from "../products/product";
import { testRender } from "../ui/testRender";
import { CustomerPicker } from "./CustomerPicker";
import { blankLine, MAX_LINES } from "./documentLine";
import type { LineValues, ManagedVatRate } from "./documentLine";
import { DocumentLines } from "./DocumentLines";
import { DocumentTotals } from "./DocumentTotals";
import type * as ProductPickerModule from "./ProductPicker";
import { useDocumentTotals } from "./useDocumentTotals";

const renders = vi.hoisted(() => new Map<string, number>());

vi.mock("./ProductPicker", async (importOriginal) => {
  const actual = await importOriginal<typeof ProductPickerModule>();
  return {
    ProductPicker: (props: Parameters<typeof actual.ProductPicker>[0]): JSX.Element => {
      const name = props["aria-label"] ?? "";
      renders.set(name, (renders.get(name) ?? 0) + 1);
      return <actual.ProductPicker {...props} />;
    },
  };
});

type TotalsInput = components["schemas"]["TotalsInput"];

const PAUSE_MS = 450;
const PICKER_SIZE = 20;
const MANY_CUSTOMERS = 25;

const rate = (id: number, percentage: string, archived = false): ManagedVatRate => ({
  id,
  percentage,
  description: `Aliquota ${percentage}`,
  exemption_reason: "",
  archived,
  default: percentage === "22",
  version: 1,
});

const RATES = [rate(1, "22"), rate(2, "10"), rate(3, "4", true)];

const SCREW: Product = {
  ...NEW_PRODUCT,
  id: 7,
  code: "V1",
  name: "Vite",
  unit: "pz",
  net_unit_price: "1.2345",
  vat_rate: rate(2, "10"),
  version: 1,
};

const customer = (id: number, change: Partial<Customer> = {}): Customer => ({
  ...NEW_CUSTOMER,
  id,
  name: `Cliente ${String(id)}`,
  version: 1,
  ...change,
});

const server = {
  product: SCREW,
  customers: [] as Customer[],
  queries: [] as string[],
  sent: [] as TotalsInput[],
  held: [] as (() => void)[],
  hold: false,
  holdReads: false,
  failRecords: false,
};

const totalsFor = (body: TotalsInput): Response => {
  const amounts = body.lines.map((line) =>
    Math.round(Number(line.quantity) * Number(line.net_unit_price) * 100),
  );
  const net = amounts.reduce((sum, amount) => sum + amount, 0);
  return Response.json({
    line_net_cents: amounts,
    totals: {
      net_cents: net,
      vat_cents: 0,
      gross_cents: net,
      vat_summary: [
        {
          vat_rate_id: 1,
          percentage: "22",
          description: "Ordinaria",
          taxable_cents: net,
          vat_cents: 0,
        },
      ],
    },
  });
};

const respond = async (request: Request): Promise<Response> => {
  const url = new URL(request.url);
  if (url.pathname === "/api/v1/document-totals") {
    const body = (await request.json()) as TotalsInput;
    server.sent.push(body);
    if (server.hold) {
      await new Promise<void>((resolve) => {
        server.held.push(resolve);
      });
    }
    return totalsFor(body);
  }
  if (server.holdReads) {
    await new Promise<void>((resolve) => {
      server.held.push(resolve);
    });
  }
  if (server.failRecords && /\/(customers|products)\/\d+$/.test(url.pathname)) {
    return new Response(null, { status: 500 });
  }
  if (url.pathname === "/api/v1/products") {
    server.queries.push(url.search);
    return Response.json({ items: [server.product], total: 1 });
  }
  if (url.pathname === "/api/v1/products/7") {
    return Response.json(SCREW);
  }
  if (url.pathname === "/api/v1/customers") {
    server.queries.push(url.search);
    const search = (url.searchParams.get("search") ?? "").toLowerCase();
    const found = server.customers.filter(
      (item) => !item.archived && item.name.toLowerCase().includes(search),
    );
    return Response.json({ items: found.slice(0, PICKER_SIZE), total: found.length });
  }
  const id = url.pathname.split("/").at(-1);
  return Response.json(server.customers.find((item) => String(item.id) === id));
};

beforeEach(() => {
  server.customers = [
    customer(1, { name: "Alfa" }),
    customer(2, { name: "Beta" }),
    customer(3, { name: "Vecchio", archived: true }),
  ];
  server.product = SCREW;
  server.queries = [];
  server.sent = [];
  server.held = [];
  server.hold = false;
  server.holdReads = false;
  server.failRecords = false;
  renders.clear();
  vi.mocked(fetch).mockImplementation((input) => {
    if (!(input instanceof Request)) {
      throw new TypeError("unexpected input");
    }
    return respond(input);
  });
});

const line = (change: Partial<LineValues> = {}): LineValues => ({
  ...blankLine(RATES),
  description: "Lavoro",
  net_unit_price: "2",
  ...change,
});

const Editor = ({
  initial,
  errors = {},
  offered = RATES,
}: {
  offered?: ManagedVatRate[];
  initial: LineValues[];
  errors?: Record<string, string>;
}): JSX.Element => {
  const form = useForm({ initialValues: { lines: initial }, initialErrors: errors });
  const totals = useDocumentTotals(form.values.lines);
  const [handlers] = useState(() => ({
    change: (index: number, patch: Partial<LineValues>): void => {
      for (const [field, value] of Object.entries(patch)) {
        form.setFieldValue(`lines.${String(index)}.${field}`, value);
      }
    },
    add: (added: LineValues): void => {
      form.insertListItem("lines", added);
    },
    remove: (index: number): void => {
      form.removeListItem("lines", index);
    },
  }));

  return (
    <>
      <DocumentLines
        lines={form.values.lines}
        rates={offered}
        amounts={totals.amounts}
        errors={form.errors}
        onChange={handlers.change}
        onAdd={handlers.add}
        onRemove={handlers.remove}
      />
      <DocumentTotals {...totals} />
    </>
  );
};

const field = (name: string): HTMLElement => screen.getByRole("textbox", { name });
const rates = (number: number): HTMLElement =>
  screen.getByRole("combobox", { name: `IVA, riga ${String(number)}` });
const product = (number: number): HTMLElement =>
  screen.getByRole("combobox", { name: `Prodotto, riga ${String(number)}` });
const totalsCard = (): HTMLElement => screen.getByRole("region", { name: "Totali" });
const addButton = (): HTMLElement => screen.getByRole("button", { name: "Aggiungi riga" });
const pause = (): Promise<void> =>
  act(() => new Promise<void>((resolve) => setTimeout(resolve, PAUSE_MS)));

describe("DocumentLines", () => {
  it("moves the focus to an added line, and to a neighbour or the button after removing", async () => {
    const user = userEvent.setup();
    testRender(<Editor initial={[line({ description: "Primo" })]} />);

    await user.click(addButton());
    expect(field("Descrizione, riga 2")).toHaveFocus();
    expect(field("Quantità, riga 2")).toHaveValue("1");
    expect(rates(2)).toHaveDisplayValue("22%");

    await user.click(screen.getByRole("button", { name: "Rimuovi riga 1" }));
    expect(field("Descrizione, riga 1")).toHaveFocus();
    expect(field("Descrizione, riga 1")).toHaveValue("");

    await user.click(screen.getByRole("button", { name: "Rimuovi riga 1" }));
    expect(addButton()).toHaveFocus();
    expect(screen.queryByRole("textbox")).not.toBeInTheDocument();
  });

  it("starts an added line with the default rate, also when it is not 22%", async () => {
    const user = userEvent.setup();
    const offered = [
      { ...rate(1, "22"), default: false },
      { ...rate(2, "10"), default: true },
    ];
    testRender(<Editor initial={[line()]} offered={offered} />);

    await user.click(addButton());

    expect(rates(2)).toHaveDisplayValue("10%");
  });

  it("leaves the rate of an added line empty when no rate is the default", async () => {
    const user = userEvent.setup();
    testRender(<Editor initial={[line()]} offered={[{ ...rate(1, "22"), default: false }]} />);

    await user.click(addButton());

    expect(rates(2)).toHaveValue("");
  });

  it("fills the line from the chosen product and keeps the texts when it is cleared", async () => {
    const user = userEvent.setup();
    testRender(<Editor initial={[line({ description: "", quantity: "3" })]} />);

    await user.click(product(1));
    await user.click(await screen.findByRole("option", { name: "V1 - Vite" }));

    expect(field("Descrizione, riga 1")).toHaveValue("Vite");
    expect(field("Unità, riga 1")).toHaveValue("pz");
    expect(field("Prezzo netto, riga 1")).toHaveValue("1,2345");
    expect(rates(1)).toHaveDisplayValue("10%");
    expect(field("Quantità, riga 1")).toHaveValue("3");
    expect(product(1)).toHaveValue("V1");
    expect(server.queries).toContain("?status=active&page_size=20");

    await user.clear(product(1));
    await user.tab();

    expect(product(1)).toHaveValue("");
    expect(field("Descrizione, riga 1")).toHaveValue("Vite");
    expect(field("Prezzo netto, riga 1")).toHaveValue("1,2345");
  });

  it("leaves the rate open when the one of the chosen product is archived", async () => {
    const user = userEvent.setup();
    server.product = { ...SCREW, vat_rate: rate(3, "4", true) };
    testRender(<Editor initial={[line({ description: "" })]} />);

    await user.click(product(1));
    await user.click(await screen.findByRole("option", { name: "V1 - Vite" }));

    expect(field("Descrizione, riga 1")).toHaveValue("Vite");
    expect(rates(1)).toHaveValue("");
  });

  it("searches for what is typed on a saved line, without asking for its product", async () => {
    const user = userEvent.setup();
    testRender(<Editor initial={[line({ product_id: 7, product_code: "V1" })]} />);
    expect(product(1)).toHaveValue("V1");

    await user.tab();
    await pause();
    expect(product(1)).toHaveFocus();
    expect(product(1)).toHaveValue("V1");
    await user.keyboard("vite");

    await waitFor(() => {
      expect(server.queries.at(-1)).toBe("?search=vite&status=active&page_size=20");
    });
    expect(product(1)).toHaveValue("vite");
    expect(vi.mocked(fetch).mock.calls.map(([input]) => (input as Request).url)).not.toContainEqual(
      expect.stringContaining("/api/v1/products/7"),
    );
  });

  it("keeps what is typed on a saved line when an answer arrives", async () => {
    const user = userEvent.setup();
    testRender(<Editor initial={[line({ product_id: 7, product_code: "V1" })]} />);
    server.holdReads = true;

    await user.tab();
    await user.keyboard("vi");
    await waitFor(() => {
      expect(server.held.length).toBeGreaterThan(0);
    });
    server.holdReads = false;
    await act(async () => {
      server.held.forEach((release) => {
        release();
      });
      await Promise.resolve();
    });
    await screen.findByRole("option", { name: "V1 - Vite" });
    await user.keyboard("te");

    await waitFor(() => {
      expect(server.queries.at(-1)).toBe("?search=vite&status=active&page_size=20");
    });
    expect(product(1)).toHaveValue("vite");
  });

  it("keeps the archived rate of a saved line, without offering it to other lines", () => {
    testRender(
      <Editor initial={[line({ vat_rate_id: "3", kept_rate: rate(3, "4", true) }), line()]} />,
    );

    expect(rates(1)).toHaveDisplayValue("4% (archiviata)");
    expect(within(rates(2)).queryByRole("option", { name: /archiviata/ })).not.toBeInTheDocument();
  });

  it("offers and shows the rate of a saved line that the list does not have", () => {
    testRender(<Editor initial={[line({ vat_rate_id: "9", kept_rate: rate(9, "5") }), line()]} />);

    expect(rates(1)).toHaveDisplayValue("5%");
    expect(within(rates(2)).queryByRole("option", { name: "5%" })).not.toBeInTheDocument();
  });

  it("offers and shows the rate of a chosen product that the list does not have", async () => {
    const user = userEvent.setup();
    server.product = { ...SCREW, vat_rate: rate(9, "5") };
    testRender(<Editor initial={[line()]} />);

    await user.click(product(1));
    await user.click(await screen.findByRole("option", { name: "V1 - Vite" }));

    expect(rates(1)).toHaveDisplayValue("5%");
    expect(rates(1)).toHaveValue("9");
  });

  it("shows an empty choice for a value without a rate", () => {
    testRender(<Editor initial={[line({ vat_rate_id: "99" })]} />);

    expect(rates(1)).toHaveValue("");
    expect(rates(1)).toHaveDisplayValue("");
  });

  it("does not choose a result on Enter when none is highlighted", async () => {
    const user = userEvent.setup();
    server.product = { ...SCREW, id: 8, code: "D1", name: "Dado" };
    testRender(<Editor initial={[line({ product_id: 8, product_code: "D1" })]} />);
    await user.click(product(1));
    await screen.findByRole("option", { name: "D1 - Dado" });
    await user.keyboard("{Escape}");
    server.product = SCREW;

    await user.keyboard("v");
    await screen.findByRole("option", { name: "V1 - Vite" });
    await user.keyboard("{Enter}");

    expect(rates(1)).toHaveValue("1");
    expect(field("Descrizione, riga 1")).toHaveValue("Lavoro");
  });

  it("shows an error at the field of its line", () => {
    testRender(
      <Editor
        initial={[line(), line()]}
        errors={{ "lines.1.quantity": "Valore fuori dai limiti ammessi.", lines: "Troppe righe." }}
      />,
    );

    expect(field("Quantità, riga 2")).toBeInvalid();
    expect(field("Quantità, riga 2")).toHaveAccessibleDescription(
      "Valore fuori dai limiti ammessi.",
    );
    expect(field("Quantità, riga 1")).toBeValid();
    expect(screen.getByRole("alert")).toHaveTextContent("Troppe righe.");
  });

  it("stops at 200 lines", () => {
    testRender(<Editor initial={Array.from({ length: MAX_LINES }, () => line())} />);

    expect(addButton()).toBeDisabled();
    expect(screen.getByText("Un documento può avere al massimo 200 righe.")).toBeInTheDocument();
  });

  it("does not render a line when another one changes", async () => {
    const user = userEvent.setup();
    testRender(<Editor initial={[line(), line()]} />);
    await within(totalsCard()).findByText("Totale");
    const before = renders.get("Prodotto, riga 2");

    await user.type(field("Descrizione, riga 1"), "abc");

    expect(renders.get("Prodotto, riga 2")).toBe(before);
  });
});

describe("document totals", () => {
  it("asks once after typing pauses, and not when no amount can change", async () => {
    const user = userEvent.setup();
    testRender(<Editor initial={[line()]} />);
    await within(totalsCard()).findByText("Totale");
    expect(screen.getByRole("group", { name: "Importo, riga 1" })).toHaveTextContent("2,00");

    await user.type(field("Quantità, riga 1"), "50");

    await waitFor(() => {
      expect(screen.getByRole("group", { name: "Importo, riga 1" })).toHaveTextContent("300,00");
    });
    expect(server.sent.map((body) => body.lines)).toEqual([
      [{ quantity: "1", net_unit_price: "2", vat_rate_id: 1 }],
      [{ quantity: "150", net_unit_price: "2", vat_rate_id: 1 }],
    ]);
    await user.type(field("Descrizione, riga 1"), " finito");
    await pause();
    expect(server.sent).toHaveLength(2);
  });

  it("shows no totals and says why while a line is invalid", async () => {
    const user = userEvent.setup();
    testRender(<Editor initial={[line()]} />);
    await within(totalsCard()).findByText("Totale");

    await user.clear(field("Quantità, riga 1"));

    expect(within(totalsCard()).queryByText("Totale")).not.toBeInTheDocument();
    expect(within(totalsCard()).getByRole("status")).toHaveTextContent("Totali non disponibili");
    expect(screen.getByRole("group", { name: "Importo, riga 1" })).toHaveTextContent("-");
    await pause();
    expect(server.sent).toHaveLength(1);
  });

  it("keeps the previous totals while updating and ignores a late answer", async () => {
    const user = userEvent.setup();
    testRender(<Editor initial={[line()]} />);
    await within(totalsCard()).findByText("Totale");
    server.hold = true;

    await user.type(field("Quantità, riga 1"), "0");
    await waitFor(() => {
      expect(server.held).toHaveLength(1);
    });
    expect(within(totalsCard()).getByRole("status")).toHaveTextContent("Totali in aggiornamento");
    expect(totalsCard()).toHaveTextContent("2,00");
    await user.type(field("Quantità, riga 1"), "0");
    await waitFor(() => {
      expect(server.held).toHaveLength(2);
    });
    await act(async () => {
      server.held[1]?.();
      await Promise.resolve();
    });
    await waitFor(() => {
      expect(totalsCard()).toHaveTextContent("200,00");
    });
    await act(async () => {
      server.held[0]?.();
      await Promise.resolve();
    });
    await pause();

    expect(totalsCard()).toHaveTextContent("200,00");
    expect(totalsCard()).not.toHaveTextContent("Totali in aggiornamento");
  });
});

const Chooser = ({
  initial,
  known,
}: {
  initial: number | null;
  known?: { id: number; name: string };
}): JSX.Element => {
  const [value, setValue] = useState(initial);

  return (
    <>
      <CustomerPicker label="Cliente" clearable value={value} known={known} onChange={setValue} />
      <output>{String(value)}</output>
    </>
  );
};

describe("CustomerPicker", () => {
  const picker = (): HTMLElement => screen.getByRole("combobox", { name: "Cliente" });

  it("searches on the server and works with the keyboard alone", async () => {
    const user = userEvent.setup();
    testRender(<Chooser initial={null} />);

    await user.tab();
    await user.keyboard("be");
    await waitFor(() => {
      expect(server.queries.at(-1)).toBe("?search=be&status=active&page_size=20");
    });
    await waitFor(() => {
      expect(screen.queryByRole("option", { name: "Alfa" })).not.toBeInTheDocument();
    });
    await user.keyboard("{ArrowDown}{Enter}");

    expect(screen.getByRole("status")).toHaveTextContent("2");
    expect(picker()).toHaveValue("Beta");
  });

  it("offers archived customers only when asked to", async () => {
    const user = userEvent.setup();
    testRender(<CustomerPicker label="Cliente" withArchived value={null} onChange={vi.fn()} />);

    await user.click(picker());
    await screen.findByRole("option", { name: "Alfa" });

    expect(server.queries.at(-1)).toBe("?status=all&page_size=20");
  });

  it("says when there are more results", async () => {
    const user = userEvent.setup();
    server.customers = Array.from({ length: MANY_CUSTOMERS }, (_value, index) =>
      customer(index + 1),
    );
    testRender(<Chooser initial={null} />);

    await user.click(picker());

    expect(
      await screen.findByRole("option", {
        name: "Ci sono altri risultati: scrivi per restringere.",
      }),
    ).toHaveAttribute("data-combobox-disabled");
    expect(screen.getAllByRole("option")).toHaveLength(PICKER_SIZE + 1);
  });

  it("shows an archived choice by name, says so beside it and can empty it", async () => {
    const user = userEvent.setup();
    testRender(<Chooser initial={3} />);
    await waitFor(() => {
      expect(picker()).toHaveAccessibleDescription("Cliente archiviato");
    });
    expect(picker()).toHaveValue("Vecchio");

    await user.click(picker());
    await screen.findByRole("option", { name: "Alfa" });
    await user.clear(picker());
    await user.tab();

    expect(screen.getByRole("status")).toHaveTextContent("null");
  });

  it("cannot be typed in until the name of its choice is known", async () => {
    server.holdReads = true;
    testRender(<Chooser initial={1} />);
    expect(picker()).toBeDisabled();
    await waitFor(() => {
      expect(server.held).toHaveLength(1);
    });

    await act(async () => {
      server.held[0]?.();
      await Promise.resolve();
    });

    await waitFor(() => {
      expect(picker()).toHaveValue("Alfa");
    });
    expect(picker()).toBeEnabled();
  });

  it("searches for what is typed over a saved choice", async () => {
    const user = userEvent.setup();
    testRender(<Chooser initial={1} known={{ id: 1, name: "Alfa" }} />);
    expect(picker()).toHaveValue("Alfa");

    await user.tab();
    await pause();
    await user.keyboard("be");

    await waitFor(() => {
      expect(server.queries.at(-1)).toBe("?search=be&status=active&page_size=20");
    });
    expect(picker()).toHaveValue("be");
  });

  it("does not use the known name for another customer", async () => {
    testRender(<Chooser initial={1} known={{ id: 3, name: "Vecchio" }} />);

    await waitFor(() => {
      expect(picker()).toHaveValue("Alfa");
    });
  });

  it("keeps what is typed over a saved choice when its record arrives", async () => {
    const user = userEvent.setup();
    server.holdReads = true;
    testRender(<Chooser initial={3} known={{ id: 3, name: "Vecchio" }} />);

    await user.tab();
    await user.keyboard("b");
    await waitFor(() => {
      expect(server.held.length).toBeGreaterThan(0);
    });
    server.holdReads = false;
    await act(async () => {
      server.held.forEach((release) => {
        release();
      });
      await Promise.resolve();
    });
    await waitFor(() => {
      expect(picker()).toHaveAccessibleDescription("Cliente archiviato");
    });
    await user.keyboard("e");

    await waitFor(() => {
      expect(server.queries.at(-1)).toBe("?search=be&status=active&page_size=20");
    });
    expect(picker()).toHaveValue("be");
  });

  it("shows the chosen name at once, before its record answers", async () => {
    const user = userEvent.setup();
    testRender(<Chooser initial={null} />);
    await user.click(picker());
    const option = await screen.findByRole("option", { name: "Beta" });
    server.holdReads = true;

    await user.click(option);

    expect(picker()).toHaveValue("Beta");
    expect(picker()).toBeEnabled();
  });

  it("names a choice that cannot be read by its number and says so", async () => {
    server.failRecords = true;
    testRender(<Chooser initial={6} />);

    await waitFor(() => {
      expect(picker()).toHaveValue("Cliente n. 6");
    });
    expect(picker()).toHaveAccessibleDescription("Non è stato possibile leggere il cliente.");
    expect(picker()).toBeInvalid();
  });

  it("tells customers with the same name apart in the list", async () => {
    const user = userEvent.setup();
    const address = NEW_CUSTOMER.address;
    server.customers = [
      customer(1, {
        name: "Rossi",
        vat_number: "01234567890",
        address: { ...address, city: "Esempio" },
      }),
      customer(2, { name: "Rossi", tax_code: "CODICEDIPROVA" }),
      customer(3, { name: "Rossi" }),
    ];
    testRender(<Chooser initial={null} />);

    await user.click(picker());
    await screen.findByRole("option", { name: "Rossi · 01234567890 · Esempio" });
    expect(screen.getByRole("option", { name: "Rossi · CODICEDIPROVA" })).toBeInTheDocument();
    await user.click(screen.getByRole("option", { name: "Rossi" }));

    expect(picker()).toHaveValue("Rossi");
    expect(screen.getByRole("status")).toHaveTextContent("3");
  });

  it("shows the label again when the same choice is taken again", async () => {
    const user = userEvent.setup();
    testRender(<Chooser initial={1} />);
    await waitFor(() => {
      expect(picker()).toHaveValue("Alfa");
    });

    await user.click(picker());
    await user.clear(picker());
    await user.keyboard("Al");
    await pause();
    await user.keyboard("{ArrowDown}{Enter}");

    expect(picker()).toHaveValue("Alfa");
    expect(screen.getByRole("status")).toHaveTextContent("1");
  });

  it("shows the chosen name when its record cannot be read", async () => {
    const user = userEvent.setup();
    server.failRecords = true;
    testRender(<Chooser initial={null} />);

    await user.click(picker());
    await user.click(await screen.findByRole("option", { name: "Beta" }));
    await pause();

    expect(picker()).toHaveValue("Beta");
    expect(screen.getByRole("status")).toHaveTextContent("2");
  });
});
