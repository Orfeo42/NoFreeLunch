import { TextInput } from "@mantine/core";
import type { JSX, ReactNode } from "react";

type Props = {
  label: string;
  value: string;
  onChange: (value: string) => void;
  error?: ReactNode;
  description?: ReactNode;
  inputWrapperOrder?: ("label" | "input" | "description" | "error")[];
  min?: string;
  max?: string;
  required?: boolean;
  "data-path"?: string;
};

export const DateInput = ({ onChange, ...props }: Props): JSX.Element => (
  <TextInput
    {...props}
    type="date"
    onChange={(event) => {
      onChange(event.currentTarget.value);
    }}
  />
);
