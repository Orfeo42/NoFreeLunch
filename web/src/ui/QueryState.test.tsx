import { onlineManager, useQuery } from "@tanstack/react-query";
import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { JSX } from "react";
import { describe, expect, it, vi } from "vitest";
import { NetworkError } from "../api/client";
import { QueryState } from "./QueryState";
import { testRender } from "./testRender";

type Props = {
  load: () => Promise<string>;
  initial?: string;
  fresh?: boolean;
};

const Probe = ({ load, initial, fresh }: Props): JSX.Element => {
  const query = useQuery({
    queryKey: ["probe"],
    queryFn: load,
    initialData: initial,
    retryDelay: 0,
  });

  return (
    <QueryState query={query} fresh={fresh}>
      {(data) => <p>{data}</p>}
    </QueryState>
  );
};

describe("QueryState", () => {
  it("shows loading while there is no data", () => {
    testRender(<Probe load={() => new Promise<string>(() => undefined)} />);

    expect(screen.getByRole("status", { name: "Caricamento in corso" })).toBeInTheDocument();
  });

  it("says the server cannot be reached when the browser is offline", async () => {
    onlineManager.setOnline(false);
    testRender(<Probe load={() => Promise.reject(new NetworkError(new TypeError("offline")))} />);

    expect(await screen.findByRole("alert")).toHaveTextContent("Il server non è raggiungibile.");
    expect(screen.getByRole("button", { name: "Riprova" })).toBeInTheDocument();
    onlineManager.setOnline(true);
  });

  it("shows the data", async () => {
    testRender(<Probe load={() => Promise.resolve("Pronto")} />);

    expect(await screen.findByText("Pronto")).toBeInTheDocument();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("waits for the new answer when the data must be fresh", async () => {
    let answer: (text: string) => void = () => undefined;
    const load = (): Promise<string> =>
      new Promise((resolve) => {
        answer = resolve;
      });
    testRender(<Probe load={load} initial="Vecchio" fresh />);
    expect(screen.getByRole("status", { name: "Caricamento in corso" })).toBeInTheDocument();
    expect(screen.queryByText("Vecchio")).not.toBeInTheDocument();

    answer("Nuovo");

    expect(await screen.findByText("Nuovo")).toBeInTheDocument();
  });

  it("falls back to the known data when no fresh answer comes", async () => {
    testRender(<Probe load={() => Promise.reject(new Error("boom"))} initial="Vecchio" fresh />);

    expect(await screen.findByText("Vecchio")).toBeInTheDocument();
    expect(screen.getByRole("alert")).toBeInTheDocument();
  });

  it("shows an error and retries", async () => {
    const user = userEvent.setup();
    const load = vi
      .fn<() => Promise<string>>()
      .mockRejectedValueOnce(new Error("boom"))
      .mockResolvedValue("Pronto");
    testRender(<Probe load={load} />);

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Si è verificato un errore imprevisto.",
    );
    await user.click(screen.getByRole("button", { name: "Riprova" }));

    expect(await screen.findByText("Pronto")).toBeInTheDocument();
  });

  it("keeps the old data when a refetch fails", async () => {
    const user = userEvent.setup();
    const load = vi
      .fn<() => Promise<string>>()
      .mockRejectedValueOnce(new Error("boom"))
      .mockResolvedValue("Nuovo");
    testRender(<Probe load={load} initial="Vecchio" />);

    expect(await screen.findByRole("alert")).toHaveTextContent("Dati non aggiornati");
    expect(screen.getByText("Vecchio")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Riprova" }));

    expect(await screen.findByText("Nuovo")).toBeInTheDocument();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });
});
