import { TextInput } from "@mantine/core";
import type { FormValidateInput } from "@mantine/form";
import { useQuery } from "@tanstack/react-query";
import type { QueryKey } from "@tanstack/react-query";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { api, ApiError } from "../api/client";
import type { components } from "../api/schema";
import { i18n } from "../i18n/i18n";
import { GuardedDialog } from "../ui/GuardedDialog";
import { HINT_BELOW } from "../ui/hintBelow";
import { RecordForm } from "../ui/RecordForm";
import { useRecordForm } from "../ui/useRecordForm";
import { NUMBERING_RECORD_KEY } from "./queryKeys";

const MARK_LENGTH = 20;
const DESCRIPTION_LENGTH = 100;

type Numbering = components["schemas"]["Numbering"];

type NumberingValues = Omit<components["schemas"]["NumberingInput"], "version">;

type Props = {
  numbering: Numbering | null;
  onClose: (id: number | null) => void;
};

const NEW_NUMBERING: Numbering = {
  id: 0,
  mark: "",
  description: "",
  default: false,
  archived: false,
  used: false,
  next_number: 1,
  version: 0,
};

const toValues = ({ mark, description }: Numbering): NumberingValues => ({ mark, description });

const rules = (normal: boolean): FormValidateInput<NumberingValues> => ({
  mark: (value) => {
    if (!normal && value.trim() === "") {
      return i18n.t("fieldErrors.required");
    }
    return value.trim().length > MARK_LENGTH ? i18n.t("fieldErrors.too_long") : null;
  },
  description: (value) =>
    value.length > DESCRIPTION_LENGTH ? i18n.t("fieldErrors.too_long") : null,
});

const numberingKey = ({ id, version }: Numbering): QueryKey => [
  ...NUMBERING_RECORD_KEY,
  id,
  version,
];

export const NumberingDialog = ({ numbering, onClose }: Props): JSX.Element => {
  const { t } = useTranslation();
  const id = numbering?.id ?? null;
  const query = useQuery({
    queryKey: numberingKey(numbering ?? NEW_NUMBERING),
    queryFn: async ({ signal }) => {
      if (id === null) {
        return NEW_NUMBERING;
      }
      const { data, response } = await api.GET("/api/v1/numberings/{id}", {
        params: { path: { id } },
        signal,
      });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
    initialData: numbering ?? NEW_NUMBERING,
    enabled: false,
    gcTime: 0,
  });
  const normal = id !== null && query.data.mark === "";
  let locked: string | undefined;
  if (normal) {
    locked = t("numberingsPage.normalMark");
  } else if (query.data.used) {
    locked = t("numberingsPage.usedMark");
  }
  const state = useRecordForm<NumberingValues, Numbering>({
    keepsDraft: false,
    record: query.data,
    query,
    queryKey: numberingKey,
    toValues,
    send: async (values, version) => {
      const body = { ...values, version };
      const { data, response } =
        id === null
          ? await api.POST("/api/v1/numberings", { body })
          : await api.PUT("/api/v1/numberings/{id}", { params: { path: { id } }, body });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
    validate: rules(normal),
    onSaved: (saved) => {
      onClose(saved.id);
    },
  });
  const { form } = state;

  const title = t(id === null ? "numberingsPage.createTitle" : "numberingsPage.editTitle");

  return (
    <GuardedDialog
      title={title}
      changed={state.changed}
      busy={state.saving}
      onClose={() => {
        onClose(id);
      }}
    >
      <RecordForm state={state} label={title}>
        <TextInput
          {...form.getInputProps("mark")}
          label={t("numberingsPage.mark")}
          description={locked}
          inputWrapperOrder={HINT_BELOW}
          disabled={locked !== undefined}
          autoComplete="off"
          spellCheck={false}
          data-autofocus={locked === undefined || undefined}
          required={locked === undefined}
        />
        <TextInput
          {...form.getInputProps("description")}
          label={t("numberingsPage.description")}
          data-autofocus={locked !== undefined || undefined}
        />
      </RecordForm>
    </GuardedDialog>
  );
};
