import { Text, TextInput } from "@mantine/core";
import type { JSX, ReactNode, Ref } from "react";

export type NumericInputProps = {
  label: string;
  value: string;
  onChange: (value: string) => void;
  description?: string;
  error?: ReactNode;
  unit?: string;
  ref?: Ref<HTMLInputElement>;
  "data-path"?: string;
  "data-autofocus"?: boolean;
};

type Props = NumericInputProps & {
  inputMode: "numeric" | "decimal" | "text";
};

export const NumericTextInput = ({
  label,
  value,
  onChange,
  description,
  error,
  unit,
  ref,
  inputMode,
  "data-path": dataPath,
  "data-autofocus": autofocus,
}: Props): JSX.Element => (
  <TextInput
    ref={ref}
    type="text"
    inputMode={inputMode}
    data-path={dataPath}
    data-autofocus={autofocus}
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
