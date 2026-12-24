import type { JSX } from "react";
import classes from "./DateText.module.css";
import { formatDate, formatDateTime } from "./format";

type Props = {
  value: string;
  withTime?: boolean;
};

export const DateText = ({ value, withTime = false }: Props): JSX.Element => (
  <time className={classes.date} dateTime={value}>
    {withTime ? formatDateTime(value) : formatDate(value)}
  </time>
);
