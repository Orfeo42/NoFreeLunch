import { useDebouncedValue } from "@mantine/hooks";
import { useState } from "react";
import { SEARCH_LENGTH } from "../ui/useListParams";

const DELAY_MS = 300;

export const PICKER_SIZE = 20;

export type PickerSearch = {
  search: string;
  setSearch: (search: string) => void;
  opened: boolean;
  setOpened: (opened: boolean) => void;
  term: string;
};

export const usePickerSearch = (selectedLabel: string): PickerSearch => {
  const [search, setSearch] = useState("");
  const [opened, setOpened] = useState(false);
  const typed = search === selectedLabel ? "" : search.trim().slice(0, SEARCH_LENGTH);
  const [term] = useDebouncedValue(typed, DELAY_MS);
  return { search, setSearch, opened, setOpened, term };
};
