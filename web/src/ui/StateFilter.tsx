import { SegmentedControl } from "@mantine/core";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import type { DefaultableNamespace, StateFilterValue } from "./defaultable";

const FILTERS = [
  { value: "active", key: "filterActive" },
  { value: "archived", key: "filterArchived" },
  { value: "all", key: "filterAll" },
] as const;

type Props = {
  namespace: DefaultableNamespace;
  value: StateFilterValue;
  onChange: (value: StateFilterValue) => void;
};

export const StateFilter = ({ namespace, value, onChange }: Props): JSX.Element => {
  const { t } = useTranslation();

  return (
    <SegmentedControl
      aria-label={t(`${namespace}.filterLabel`)}
      data={FILTERS.map((item) => ({ value: item.value, label: t(`${namespace}.${item.key}`) }))}
      value={value}
      onChange={(next) => {
        onChange(FILTERS.find((item) => item.value === next)?.value ?? value);
      }}
    />
  );
};
