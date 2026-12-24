import type { JSX, ReactNode } from "react";
import classes from "./CardGrid.module.css";

type Props = {
  children: ReactNode;
};

export const CardGrid = ({ children }: Props): JSX.Element => (
  <div className={classes.container}>
    <div className={classes.grid}>{children}</div>
  </div>
);
