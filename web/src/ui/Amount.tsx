import clsx from "clsx";
import type { JSX } from "react";
import classes from "./Amount.module.css";
import { formatAmount } from "./format";

type Props = {
  cents: number;
};

export const Amount = ({ cents }: Props): JSX.Element => (
  <span className={clsx(classes.amount, cents < 0 && classes.negative)}>{formatAmount(cents)}</span>
);
