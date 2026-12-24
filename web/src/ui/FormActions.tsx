import { Button, Group, Text } from "@mantine/core";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";

type Props = {
  changed: boolean;
  saving: boolean;
  saved: boolean;
  onDiscard: () => void;
};

export const FormActions = ({ changed, saving, saved, onDiscard }: Props): JSX.Element => {
  const { t } = useTranslation();
  const inactive = !changed || saving;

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
      {changed ? (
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
      <Text role="status" c="dimmed">
        {saved ? t("form.saved") : null}
      </Text>
    </Group>
  );
};
