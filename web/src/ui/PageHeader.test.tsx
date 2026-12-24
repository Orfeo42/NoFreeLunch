import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { PageHeader } from "./PageHeader";
import { testRender } from "./testRender";

describe("PageHeader", () => {
  it("shows heading, description and actions", () => {
    testRender(
      <PageHeader title="Titolo" description="Spiegazione" actions={<button>Nuovo</button>} />,
    );

    expect(screen.getByRole("heading", { level: 2, name: "Titolo" })).toBeInTheDocument();
    expect(screen.getByText("Spiegazione")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Nuovo" })).toBeInTheDocument();
  });
});
