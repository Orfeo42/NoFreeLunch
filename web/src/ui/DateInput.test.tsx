import { fireEvent, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { DateInput } from "./DateInput";
import { testRender } from "./testRender";

describe("DateInput", () => {
  it("is a date field that takes and gives the date as the API writes it", () => {
    const onChange = vi.fn();
    testRender(
      <DateInput
        label="Data"
        value="2026-03-01"
        onChange={onChange}
        min="2000-01-01"
        max="2026-12-31"
        error="Data sbagliata."
      />,
    );
    const input = screen.getByLabelText("Data");

    expect(input).toHaveAttribute("type", "date");
    expect(input).toHaveValue("2026-03-01");
    expect(input).toHaveAttribute("min", "2000-01-01");
    expect(input).toHaveAttribute("max", "2026-12-31");
    expect(input).toBeInvalid();
    expect(input).toHaveAccessibleDescription("Data sbagliata.");

    fireEvent.change(input, { target: { value: "2026-02-28" } });

    expect(onChange).toHaveBeenCalledWith("2026-02-28");
  });
});
