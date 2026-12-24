import { Alert, Stack, Text } from "@mantine/core";
import { IconAlertCircle, IconAlertTriangle } from "@tabler/icons-react";
import { useRef } from "react";
import type { JSX, ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { errorMessage } from "../api/errorMessage";
import { ConfirmButton } from "./ConfirmButton";
import { FormActions } from "./FormActions";
import { UnsavedGuard } from "./UnsavedGuard";
import type { RecordFormState } from "./useRecordForm";

type Props<Values> = {
  state: RecordFormState<Values>;
  label: string;
  children: ReactNode;
  cancelPath?: string;
  unsavedElsewhere?: boolean;
  supersededLink?: ReactNode;
  reloadable?: boolean;
  ready?: boolean;
};

export const RecordForm = <Values,>({
  state,
  label,
  children,
  cancelPath,
  unsavedElsewhere = false,
  supersededLink,
  reloadable = true,
  ready,
}: Props<Values>): JSX.Element => {
  const { t } = useTranslation();
  const element = useRef<HTMLFormElement>(null);

  const reload = async (): Promise<void> => {
    if (await state.reload()) {
      element.current?.querySelector("input")?.focus();
    }
  };

  return (
    <>
      <form ref={element} noValidate aria-label={label} onSubmit={state.submit}>
        <Stack gap="lg">
          {children}
          {state.superseded === null ? null : (
            <Alert color="orange" role="alert" icon={<IconAlertTriangle aria-hidden />}>
              <Stack gap="sm" align="flex-start">
                <Text size="sm">{errorMessage(state.superseded)}</Text>
                {supersededLink}
                {reloadable ? (
                  <ConfirmButton
                    label={t("common.reload")}
                    title={t("recordForm.reloadTitle")}
                    message={t("recordForm.reloadMessage")}
                    loading={state.reloading}
                    onConfirm={() => {
                      void reload();
                    }}
                  />
                ) : null}
              </Stack>
            </Alert>
          )}
          {state.failure === null ? null : (
            <Alert color="red" icon={<IconAlertCircle aria-hidden />}>
              {errorMessage(state.failure)}
            </Alert>
          )}
          <FormActions
            changed={state.changed}
            saving={state.saving}
            saved={state.saved}
            onDiscard={state.discard}
            cancelPath={cancelPath}
            ready={ready}
          />
        </Stack>
      </form>
      <UnsavedGuard unsaved={state.changed || unsavedElsewhere} />
    </>
  );
};
