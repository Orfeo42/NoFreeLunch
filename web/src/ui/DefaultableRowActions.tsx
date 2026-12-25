import { Button, Group } from "@mantine/core";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { ConfirmButton } from "./ConfirmButton";
import type { DefaultableAction, DefaultableNamespace } from "./defaultable";
import { ROW_FOCUS_ATTRIBUTE } from "./useRowFocus";

type Props = {
  namespace: DefaultableNamespace;
  id: number;
  name: string;
  archived: boolean;
  isDefault: boolean;
  pending: DefaultableAction | null;
  onEdit: () => void;
  onAction: (action: DefaultableAction) => void;
};

export const DefaultableRowActions = ({
  namespace,
  id,
  name,
  archived,
  isDefault,
  pending,
  onEdit,
  onAction,
}: Props): JSX.Element => {
  const { t } = useTranslation();

  return (
    <Group gap="xs" justify="flex-end" {...{ [ROW_FOCUS_ATTRIBUTE]: id }}>
      <Button variant="default" aria-label={t(`${namespace}.editOf`, { name })} onClick={onEdit}>
        {t(`${namespace}.edit`)}
      </Button>
      {archived ? (
        <Button
          variant="default"
          loading={pending !== null}
          aria-label={t(`${namespace}.restoreOf`, { name })}
          onClick={() => {
            onAction("restore");
          }}
        >
          {t(`${namespace}.restore`)}
        </Button>
      ) : null}
      {archived || isDefault ? null : (
        <>
          <Button
            variant="default"
            loading={pending === "default"}
            aria-label={t(`${namespace}.makeDefaultOf`, { name })}
            onClick={() => {
              onAction("default");
            }}
          >
            {t(`${namespace}.makeDefault`)}
          </Button>
          <ConfirmButton
            label={t(`${namespace}.archive`)}
            aria-label={t(`${namespace}.archiveOf`, { name })}
            title={t(`${namespace}.archiveTitle`)}
            message={t(`${namespace}.archiveMessage`, { name })}
            loading={pending === "archive"}
            onConfirm={() => {
              onAction("archive");
            }}
          />
        </>
      )}
    </Group>
  );
};
