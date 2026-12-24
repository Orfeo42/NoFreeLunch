import {
  Anchor,
  Autocomplete,
  Input,
  SegmentedControl,
  Select,
  SimpleGrid,
  Stack,
  Switch,
  Text,
  Textarea,
  TextInput,
} from "@mantine/core";
import { hasLength } from "@mantine/form";
import type { FormValidateInput } from "@mantine/form";
import { useQueryClient } from "@tanstack/react-query";
import type { UseQueryResult } from "@tanstack/react-query";
import { useState } from "react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { api, ApiError } from "../api/client";
import type { components } from "../api/schema";
import { i18n } from "../i18n/i18n";
import { ArchiveActions } from "../ui/ArchiveActions";
import type { ArchiveAction } from "../ui/ArchiveActions";
import { decimalText, parseDecimal } from "../ui/decimal";
import { DecimalInput } from "../ui/DecimalInput";
import { formatPercentage } from "../ui/format";
import { PageHeader } from "../ui/PageHeader";
import { RecordForm } from "../ui/RecordForm";
import { recordKey } from "../ui/recordState";
import { TitledCard } from "../ui/TitledCard";
import { useOpenCreated } from "../ui/useOpenCreated";
import { useRecordForm } from "../ui/useRecordForm";
import { VAT_RATE_LIST_KEY } from "../vatRates/queryKeys";
import { PRODUCTS_KEY } from "./product";
import type { Product } from "./product";

const CODE_LENGTH = 50;
const NAME_LENGTH = 200;
const DESCRIPTION_LENGTH = 2000;
const UNIT_LENGTH = 20;
const PRICE_DECIMALS = 4;
const DESCRIPTION_ROWS = 3;
const DEFAULT_PERCENTAGE = "22";
const UNITS = ["pz", "h", "kg", "m", "l"];
const CURRENCY = "€";

type ProductInput = components["schemas"]["ProductInput"];
type VatRate = components["schemas"]["VatRate"];

type ProductValues = Omit<ProductInput, "version" | "vat_rate_id"> & {
  vat_rate_id: string;
};

type Props = {
  product: Product;
  query: UseQueryResult<Product>;
  activeRates: VatRate[];
};

const language = (): string => i18n.resolvedLanguage ?? "it";

const rules = (options: VatRate[]): FormValidateInput<ProductValues> => {
  const tooLong = i18n.t("fieldErrors.too_long");
  const required = i18n.t("fieldErrors.required");
  const code = hasLength({ max: CODE_LENGTH }, tooLong);
  const name = hasLength({ max: NAME_LENGTH }, tooLong);
  return {
    code: (value) => (value === "" ? required : code(value)),
    name: (value) => (value === "" ? required : name(value)),
    description: hasLength({ max: DESCRIPTION_LENGTH }, tooLong),
    unit: hasLength({ max: UNIT_LENGTH }, tooLong),
    net_unit_price: (value) => {
      if (value.trim() === "") {
        return required;
      }
      return parseDecimal(value, PRICE_DECIMALS, language()) === null
        ? i18n.t("fieldErrors.invalid")
        : null;
    },
    vat_rate_id: (value) => (options.some((rate) => String(rate.id) === value) ? null : required),
  };
};

const toInput = (values: ProductValues, version: number): ProductInput => {
  const price = parseDecimal(values.net_unit_price, PRICE_DECIMALS, language());
  if (price === null) {
    throw new Error("price not validated");
  }
  return {
    ...values,
    net_unit_price: price,
    vat_rate_id: Number(values.vat_rate_id),
    track_stock: values.kind === "goods" && values.track_stock,
    version,
  };
};

export const ProductForm = ({ product, query, activeRates }: Props): JSX.Element => {
  const { t } = useTranslation();
  const openCreated = useOpenCreated("/products");
  const queryClient = useQueryClient();
  const creating = product.id === 0;
  const [preselected] = useState(
    () => activeRates.find((rate) => rate.percentage === DEFAULT_PERCENTAGE)?.id,
  );
  const own = product.vat_rate;
  const options =
    creating || (!own.archived && activeRates.some((rate) => rate.id === own.id))
      ? activeRates
      : [...activeRates.filter((rate) => rate.id !== own.id), own];
  const state = useRecordForm<ProductValues, Product>({
    record: product,
    query,
    queryKey: ({ id }) => recordKey(PRODUCTS_KEY, String(id)),
    toValues: (record) => {
      const rate = record.id === 0 ? preselected : record.vat_rate.id;
      return {
        code: record.code,
        name: record.name,
        description: record.description,
        unit: record.unit,
        net_unit_price: decimalText(record.net_unit_price, language()),
        vat_rate_id: rate === undefined ? "" : String(rate),
        kind: record.kind,
        track_stock: record.track_stock,
      };
    },
    send: async (values, version) => {
      const body = toInput(values, version);
      try {
        const { data, response } = creating
          ? await api.POST("/api/v1/products", { body })
          : await api.PUT("/api/v1/products/{id}", {
              params: { path: { id: product.id } },
              body,
            });
        if (data === undefined) {
          throw new ApiError(response.status, null);
        }
        return data;
      } catch (error: unknown) {
        void queryClient.invalidateQueries({ queryKey: VAT_RATE_LIST_KEY });
        throw error;
      }
    },
    onSaved: (saved) => {
      if (creating) {
        openCreated(saved.id);
      }
    },
    validate: rules(options),
  });
  const { form } = state;

  const changeArchive = async (action: ArchiveAction): Promise<Product> => {
    const request = { params: { path: { id: product.id } } };
    const { data, response } =
      action === "archive"
        ? await api.POST("/api/v1/products/{id}/archive", request)
        : await api.POST("/api/v1/products/{id}/restore", request);
    if (data === undefined) {
      throw new ApiError(response.status, null);
    }
    return data;
  };

  const rateOptions = options.map((rate) => ({
    value: String(rate.id),
    label: t(rate.archived ? "productsPage.archivedRateOption" : "productsPage.rateOption", {
      percentage: formatPercentage(rate.percentage),
      description: rate.description,
    }),
  }));
  const selected = rateOptions.find((option) => option.value === form.values.vat_rate_id);

  return (
    <>
      <PageHeader title={creating ? t("productsPage.newProduct") : product.name} />
      <Stack gap="lg" maw="40rem">
        {creating ? null : (
          <ArchiveActions
            archived={product.archived}
            unsaved={state.changed || state.saving}
            title={t("productsPage.archiveTitle")}
            message={t("productsPage.archiveMessage")}
            send={changeArchive}
            onDone={state.adopt}
          />
        )}
        <RecordForm
          state={state}
          label={t("productsPage.formLabel")}
          cancelPath={creating ? "/products" : undefined}
        >
          <TitledCard title={t("productsPage.data")}>
            <Input.Wrapper label={t("productsPage.kind")} labelElement="div">
              <div>
                <SegmentedControl
                  {...form.getInputProps("kind")}
                  aria-label={t("productsPage.kind")}
                  data={[
                    { value: "goods", label: t("productsPage.goods") },
                    { value: "service", label: t("productsPage.service") },
                  ]}
                />
              </div>
            </Input.Wrapper>
            <TextInput
              {...form.getInputProps("code")}
              label={t("productsPage.code")}
              autoCapitalize="off"
              spellCheck={false}
              required
            />
            <TextInput {...form.getInputProps("name")} label={t("productsPage.name")} required />
            <Textarea
              {...form.getInputProps("description")}
              label={t("productsPage.description")}
              autosize
              minRows={DESCRIPTION_ROWS}
            />
            {form.values.kind === "goods" ? (
              <Switch
                {...form.getInputProps("track_stock", { type: "checkbox" })}
                label={t("productsPage.trackStock")}
              />
            ) : null}
          </TitledCard>
          <TitledCard title={t("productsPage.pricing")}>
            <SimpleGrid cols={{ base: 1, sm: 2 }} spacing="md">
              <DecimalInput
                {...form.getInputProps("net_unit_price")}
                label={t("productsPage.netUnitPrice")}
                value={form.values.net_unit_price}
                onChange={(value) => {
                  form.setFieldValue("net_unit_price", value);
                }}
                unit={CURRENCY}
              />
              <Autocomplete
                {...form.getInputProps("unit")}
                label={t("productsPage.unit")}
                data={UNITS}
              />
            </SimpleGrid>
            <Select
              {...form.getInputProps("vat_rate_id")}
              label={t("productsPage.vatRate")}
              data={rateOptions}
              value={selected?.value ?? null}
              allowDeselect={false}
              required
            />
            {activeRates.length === 0 ? (
              <Text size="sm">
                {t("productsPage.noActiveRates")}{" "}
                <Anchor component={Link} to="/settings/vat-rates" inherit>
                  {t("productsPage.manageRates")}
                </Anchor>
              </Text>
            ) : null}
          </TitledCard>
        </RecordForm>
      </Stack>
    </>
  );
};
