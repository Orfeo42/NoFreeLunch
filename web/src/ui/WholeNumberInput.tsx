import type { JSX } from "react";
import { NumericTextInput } from "./NumericTextInput";
import type { NumericInputProps } from "./NumericTextInput";

export const WholeNumberInput = (props: NumericInputProps): JSX.Element => (
  <NumericTextInput {...props} inputMode="numeric" />
);
