import { CheckIcon, Select } from "@mantine/core";
import { useRef } from "react";
import type { JSX, ReactNode } from "react";
import { useTranslation } from "react-i18next";
import type { PickerSearch } from "./usePickerSearch";

const MORE_VALUE = "more";
const DROPDOWN_WIDTH = 320;
const CHECK_SIZE = 12;

export type SearchSelectOption = { value: string; label: string; text?: string };

export type SearchSelectProps = {
  label: string;
  "aria-label"?: string;
  "data-path"?: string;
  placeholder?: string;
  error?: ReactNode;
  required?: boolean;
  clearable?: boolean;
  size?: string;
  inputWrapperOrder?: ("label" | "input" | "description" | "error")[];
};

type Props = SearchSelectProps & {
  disabled?: boolean;
  description?: ReactNode;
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
  const unhighlightedEnter = useRef(false);
  const chosen = selected?.label ?? "";
  const unchosen = picker.search !== chosen;
  const listed = selected === null || results.some((item) => item.value === selected.value);
  const data = [
    ...results.map((item) =>
      item.value === selected?.value ? { value: item.value, label: selected.label } : item,
    ),
    ...(listed ? [] : [selected]),
    ...(total > results.length
      ? [{ value: MORE_VALUE, label: t("picker.more"), disabled: true }]
      : []),
  ];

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
        listed
          ? options
          : options.filter((option) => !("value" in option) || option.value !== selected.value)
      }
      renderOption={({ option, checked }) => (
        <>
          {checked ? <CheckIcon size={CHECK_SIZE} aria-hidden /> : null}
          <span>{results.find((item) => item.value === option.value)?.text ?? option.label}</span>
        </>
      )}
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
      data-unchosen={unchosen || undefined}
      onKeyDown={(event) => {
        if (event.key !== "Enter") {
          return;
        }
        const list = document.getElementById(
          event.currentTarget.getAttribute("aria-controls") ?? "",
        );
        unhighlightedEnter.current = list?.querySelector("[data-combobox-selected]") === null;
        if (picker.opened || unchosen) {
          event.preventDefault();
        }
      }}
      onKeyUp={() => {
        unhighlightedEnter.current = false;
      }}
      onOptionSubmit={(value) => {
        if (value === selected?.value) {
          picker.setSearch(chosen);
        }
      }}
      onChange={(value) => {
        if (!unhighlightedEnter.current) {
          onChange(value);
        }
      }}
    />
  );
};
