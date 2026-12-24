import type { JSX } from "react";
import { NumericTextInput } from "./NumericTextInput";
import type { NumericInputProps } from "./NumericTextInput";

type Props = NumericInputProps & {
  signed?: boolean;
};

export const DecimalInput = ({ signed = false, ...props }: Props): JSX.Element => (
  <NumericTextInput {...props} inputMode={signed ? "text" : "decimal"} />
);
