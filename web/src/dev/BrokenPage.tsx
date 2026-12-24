import type { JSX } from "react";

export const BrokenPage = (): JSX.Element => {
  throw new Error("demo page failure");
};
