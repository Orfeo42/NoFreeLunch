import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { RecordActions } from "./RecordActions";
import { StatusBadge } from "./StatusBadge";

export type ArchiveAction = "archive" | "restore";

type Props<T> = {
  archived: boolean;
  unsaved: boolean;
  title: string;
  message: string;
  send: (action: ArchiveAction) => Promise<T>;
  onDone: (answer: T) => Promise<void>;
};

export const ArchiveActions = <T,>({
  archived,
  unsaved,
  title,
  message,
  send,
  onDone,
}: Props<T>): JSX.Element => {
  const { t } = useTranslation();

  return (
    <RecordActions
      state={String(archived)}
      badge={archived ? <StatusBadge tone="warning" label={t("archive.badge")} /> : null}
      actions={
        archived
          ? [{ name: "restore", label: t("archive.restore") }]
          : [{ name: "archive", label: t("archive.archive"), confirm: { title, message } }]
      }
      unsaved={unsaved}
      blockedText={t("archive.blocked")}
      send={send}
      onDone={onDone}
    />
  );
};
