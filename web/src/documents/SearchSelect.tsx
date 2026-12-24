import { Select } from "@mantine/core";
import type { JSX, ReactNode } from "react";
import { useTranslation } from "react-i18next";
import type { PickerSearch } from "./usePickerSearch";

const MORE_VALUE = "more";
const DROPDOWN_WIDTH = 320;

export type SearchSelectOption = { value: string; label: string };

export type SearchSelectProps = {
  label: string;
  "aria-label"?: string;
  "data-path"?: string;
  placeholder?: string;
  error?: ReactNode;
  required?: boolean;
  clearable?: boolean;
  size?: string;
};

type Props = SearchSelectProps & {
  picker: PickerSearch;
  selected: SearchSelectOption | null;
  results: SearchSelectOption[];
  total: number;
  loading: boolean;
  failure: string | null;
  onChange: (value: string | null) => void;
};

export const SearchSelect = ({
  picker,
  selected,
  results,
  total,
  loading,
  failure,
  onChange,
  clearable = false,
  required = false,
  ...field
}: Props): JSX.Element => {
  const { t } = useTranslation();
  const listed = selected === null || results.some((item) => item.value === selected.value);
  const data = [
    ...results.map((item) => (item.value === selected?.value ? selected : item)),
    ...(listed ? [] : [selected]),
    ...(total > results.length
      ? [{ value: MORE_VALUE, label: t("picker.more"), disabled: true }]
      : []),
  ];
  const searching = picker.search !== "" && picker.search !== selected?.label;

  return (
    <Select
      {...field}
      withAsterisk={required}
      aria-required={required || undefined}
      searchable
      openOnFocus={false}
      clearable={clearable}
      allowDeselect={false}
      clearButtonProps={{ "aria-label": t("picker.clear") }}
      autoComplete="off"
      data={data}
      value={selected?.value ?? null}
      searchValue={picker.search}
      onSearchChange={picker.setSearch}
      dropdownOpened={picker.opened}
      onDropdownOpen={() => {
        picker.setOpened(true);
      }}
      onDropdownClose={() => {
        picker.setOpened(false);
      }}
      filter={({ options }) =>
        !listed && searching
          ? options.filter((option) => !("value" in option) || option.value !== selected.value)
          : options
      }
      comboboxProps={{ width: DROPDOWN_WIDTH, position: "bottom-start" }}
      nothingFoundMessage={failure ?? t(loading ? "common.loading" : "picker.none")}
      onFocus={(event) => {
        event.currentTarget.select();
      }}
      onBlur={() => {
        if (clearable && picker.search === "" && selected !== null) {
          onChange(null);
        }
      }}
      onChange={onChange}
    />
  );
};
