import { Text, TextInput } from "@mantine/core";
import type { JSX, ReactNode, Ref } from "react";

export type NumericInputProps = {
  label: string;
  value: string;
  onChange: (value: string) => void;
  description?: string;
  error?: ReactNode;
  unit?: string;
  required?: boolean;
  ref?: Ref<HTMLInputElement>;
  size?: string;
  "aria-label"?: string;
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
  required = false,
  ref,
  size,
  "aria-label": accessibleLabel,
  inputMode,
  "data-path": dataPath,
  "data-autofocus": autofocus,
}: Props): JSX.Element => (
  <TextInput
    ref={ref}
    size={size}
    aria-label={accessibleLabel}
    type="text"
    inputMode={inputMode}
    data-path={dataPath}
    data-autofocus={autofocus}
    autoComplete="off"
    label={label}
    withAsterisk={required}
    aria-required={required || undefined}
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
