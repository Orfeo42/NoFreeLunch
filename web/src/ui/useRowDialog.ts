import { useState } from "react";
import { focusRowActions } from "./rowActions";

type RowDialog<A extends string> = {
  opened: { id: number; action: A } | null;
  open: (id: number, action: A) => void;
  close: () => void;
};

export const useRowDialog = <A extends string>(): RowDialog<A> => {
  const [opened, setOpened] = useState<{ id: number; action: A } | null>(null);

  return {
    opened,
    open: (id, action) => {
      setOpened({ id, action });
    },
    close: () => {
      if (opened !== null) {
        setOpened(null);
        focusRowActions(opened.id);
      }
    },
  };
};
