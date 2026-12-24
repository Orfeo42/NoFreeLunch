import { Text, TextInput } from "@mantine/core";
import type { JSX, ReactNode, Ref } from "react";

type Props = {
  label: string;
  value: string;
  onChange: (value: string) => void;
  description?: string;
  error?: ReactNode;
  unit?: string;
  ref?: Ref<HTMLInputElement>;
  path?: string;
};

export const WholeNumberInput = ({
  label,
  value,
  onChange,
  description,
  error,
  unit,
  ref,
  path,
}: Props): JSX.Element => (
  <TextInput
    ref={ref}
    data-path={path}
    type="text"
    inputMode="numeric"
    autoComplete="off"
    label={label}
    description={description}
    error={error}
    value={value}
    rightSection={
      unit === undefined ? undefined : (
        <Text size="sm" c="dimmed">
          {unit}
        </Text>
      )
    }
    rightSectionWidth={
      unit === undefined ? undefined : `calc(${String(unit.length)}ch + var(--mantine-spacing-lg))`
    }
    onChange={(event) => {
      onChange(event.currentTarget.value);
    }}
    onPaste={(event) => {
      const pasted = event.clipboardData.getData("text").trim();
      if (!/[\r\n]/.test(pasted)) {
        return;
      }
      event.preventDefault();
      const { selectionStart, selectionEnd } = event.currentTarget;
      const before = value.slice(0, selectionStart ?? value.length);
      const after = value.slice(selectionEnd ?? value.length);
      onChange(`${before}${pasted.replace(/[\r\n]+/g, " ")}${after}`);
    }}
  />
);
