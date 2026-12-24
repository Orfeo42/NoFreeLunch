import {
  Alert,
  Button,
  Group,
  Input,
  SegmentedControl,
  Stack,
  Text,
  TextInput,
} from "@mantine/core";
import { useForm } from "@mantine/form";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { IconAlertCircle } from "@tabler/icons-react";
import { useEffect, useRef } from "react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { api, ApiError } from "../api/client";
import { errorMessage } from "../api/errorMessage";
import { fieldErrors } from "../api/fieldErrors";
import type { components } from "../api/schema";
import { i18n } from "../i18n/i18n";
import { DateInput } from "../ui/DateInput";
import { parseDecimal } from "../ui/decimal";
import { decimalError } from "../ui/decimalError";
import { DecimalInput } from "../ui/DecimalInput";
import { GuardedDialog } from "../ui/GuardedDialog";
import { today } from "../ui/today";
import { STOCK_KEY } from "./queryKeys";

const QUANTITY_DECIMALS = 3;
const REASON_LENGTH = 200;
const FIRST_DATE = "2000-01-01";
const KINDS = ["load", "unload", "correction"] as const;

type MovementInput = components["schemas"]["StockMovementInput"];

type Props = {
  productId: number;
  unit: string;
  onClose: () => void;
  onSaved: () => void;
  onUnsavedChange: (unsaved: boolean) => void;
};

const language = (): string => i18n.resolvedLanguage ?? "it";

const parseQuantity = (text: string, kind: MovementInput["kind"]): string | null =>
  parseDecimal(text, QUANTITY_DECIMALS, language(), kind === "correction");

export const MovementDialog = ({
  productId,
  unit,
  onClose,
  onSaved,
  onUnsavedChange,
}: Props): JSX.Element => {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const sending = useRef(false);
  const form = useForm<MovementInput>({
    initialValues: { kind: "load", date: today(), quantity: "", reason: "" },
    validate: {
      quantity: (value, values) => {
        if (value.trim() === "") {
          return t("fieldErrors.required");
        }
        return (
          decimalError(value, QUANTITY_DECIMALS, language(), values.kind === "correction") ??
          (Number(parseQuantity(value, values.kind)) === 0 ? t("fieldErrors.invalid") : null)
        );
      },
      date: (value) => (value === "" ? t("fieldErrors.required") : null),
      reason: (value, values) => {
        if (values.kind === "correction" && value.trim() === "") {
          return t("fieldErrors.required");
        }
        return value.length > REASON_LENGTH ? t("fieldErrors.too_long") : null;
      },
    },
  });
  const changed = form.isDirty();

  useEffect(() => {
    onUnsavedChange(changed);
    return () => {
      onUnsavedChange(false);
    };
  }, [changed, onUnsavedChange]);

  const focusFirst = ([first]: string[]): void => {
    if (first !== undefined) {
      form.getInputNode(first)?.focus();
    }
  };

  const save = useMutation({
    mutationFn: async (body: MovementInput) => {
      const { data, response } = await api.POST("/api/v1/products/{id}/stock-movements", {
        params: { path: { id: productId } },
        body,
      });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
    onSuccess: (level) => {
      queryClient.setQueryData([...STOCK_KEY, "level", productId], level);
      void queryClient.invalidateQueries({ queryKey: STOCK_KEY });
      onSaved();
    },
    onError: (error) => {
      sending.current = false;
      void queryClient.invalidateQueries({ queryKey: STOCK_KEY });
      const errors = fieldErrors(error, {
        date: { out_of_range: t("stockPage.dateOutOfRange") },
      });
      form.setErrors(errors);
      focusFirst(Object.keys(errors));
    },
  });

  const rejected = Object.keys(fieldErrors(save.error));
  const general = rejected.length === 0 || rejected.some((path) => !(path in form.values));
  const correction = form.values.kind === "correction";
  const title = t("stockPage.newMovement");

  return (
    <GuardedDialog title={title} changed={changed} busy={save.isPending} onClose={onClose}>
      <form
        noValidate
        aria-label={title}
        onSubmit={(event) => {
          form.onSubmit(
            (values) => {
              const quantity = parseQuantity(values.quantity, values.kind);
              if (quantity === null || sending.current) {
                return;
              }
              sending.current = true;
              save.mutate({ ...values, quantity });
            },
            (errors) => {
              focusFirst(Object.keys(errors));
            },
          )(event);
        }}
      >
        <Stack gap="md">
          <Input.Wrapper label={t("stockPage.kind")} labelElement="div">
            <div>
              <SegmentedControl
                aria-label={t("stockPage.kind")}
                data={KINDS.map((kind) => ({ value: kind, label: t(`stockPage.${kind}`) }))}
                value={form.values.kind}
                onChange={(value) => {
                  form.setFieldValue("kind", KINDS.find((kind) => kind === value) ?? "load");
                  form.clearFieldError("quantity");
                  form.clearFieldError("reason");
                }}
              />
            </div>
          </Input.Wrapper>
          <DecimalInput
            {...form.getInputProps("quantity")}
            label={t("stockPage.quantity")}
            description={correction ? t("stockPage.correctionHint") : undefined}
            value={form.values.quantity}
            onChange={(value) => {
              form.setFieldValue("quantity", value);
            }}
            unit={unit === "" ? undefined : unit}
            signed={correction}
            data-autofocus
            required
          />
          <DateInput
            {...form.getInputProps("date")}
            label={t("stockPage.date")}
            value={form.values.date}
            onChange={(value) => {
              form.setFieldValue("date", value);
            }}
            min={FIRST_DATE}
            max={today()}
            required
          />
          <TextInput
            {...form.getInputProps("reason")}
            label={t("stockPage.reason")}
            required={correction}
          />
          <Text size="sm" c="dimmed">
            {t("stockPage.final")}
          </Text>
          {save.isError && general ? (
            <Alert color="red" icon={<IconAlertCircle aria-hidden />}>
              {errorMessage(save.error)}
            </Alert>
          ) : null}
          <Group justify="flex-end">
            <Button type="submit" loading={save.isPending}>
              {t("stockPage.record")}
            </Button>
          </Group>
        </Stack>
      </form>
    </GuardedDialog>
  );
};
