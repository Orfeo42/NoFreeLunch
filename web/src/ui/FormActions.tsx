import { Button, Group, Text } from "@mantine/core";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import classes from "./FormActions.module.css";

type Props = {
  changed: boolean;
  saving: boolean;
  saved: boolean;
  onDiscard: () => void;
  cancelPath?: string;
  ready?: boolean;
};

export const FormActions = ({
  changed,
  saving,
  saved,
  onDiscard,
  cancelPath,
  ready = false,
}: Props): JSX.Element => {
  const { t } = useTranslation();
  const inactive = !(changed || ready) || saving;

  return (
    <Group gap="sm">
      <Button
        type="submit"
        loading={saving}
        data-disabled={inactive || undefined}
        aria-disabled={inactive}
        renderRoot={(props) => <button {...props} disabled={false} />}
        onClick={(event) => {
          if (inactive) {
            event.preventDefault();
          }
        }}
      >
        {t("form.save")}
      </Button>
      {cancelPath === undefined ? null : (
        <Button component={Link} to={cancelPath} variant="default">
          {t("common.cancel")}
        </Button>
      )}
      {changed && cancelPath === undefined ? (
        <Button
          variant="default"
          disabled={saving}
          onClick={(event) => {
            event.currentTarget.form?.querySelector("input")?.focus();
            onDiscard();
          }}
        >
          {t("form.discard")}
        </Button>
      ) : null}
      <Text role="status" c="dimmed" className={classes.status}>
        {saved ? t("form.saved") : null}
      </Text>
    </Group>
  );
};
