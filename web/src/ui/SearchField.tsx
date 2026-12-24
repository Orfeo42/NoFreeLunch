import { TextInput } from "@mantine/core";
import { IconSearch } from "@tabler/icons-react";
import { useEffect, useEffectEvent, useState } from "react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { SEARCH_LENGTH } from "./useListParams";

const DELAY_MS = 300;
const ICON_SIZE = 16;

type Props = {
  label: string;
  value: string;
  onSearch: (search: string) => void;
};

export const SearchField = ({ label, value, onSearch }: Props): JSX.Element => {
  const { t } = useTranslation();
  const [state, setState] = useState({ seen: value, sent: value, text: value });
  if (value !== state.seen) {
    setState({
      seen: value,
      sent: value,
      text: value === state.sent ? state.text : value,
    });
  }
  const { text } = state;
  const tooLong = text.length > SEARCH_LENGTH;

  const send = useEffectEvent(() => {
    if (text !== value) {
      setState((current) => ({ ...current, sent: text }));
      onSearch(text);
    }
  });

  useEffect(() => {
    if (tooLong) {
      return undefined;
    }
    const timer = setTimeout(send, DELAY_MS);
    return () => {
      clearTimeout(timer);
    };
  }, [text, tooLong]);

  return (
    <TextInput
      type="search"
      w={{ base: "100%", sm: "20rem" }}
      label={label}
      leftSection={<IconSearch size={ICON_SIZE} aria-hidden />}
      value={text}
      error={tooLong ? t("fieldErrors.too_long") : undefined}
      onChange={(event) => {
        const next = event.currentTarget.value;
        setState((current) => ({ ...current, text: next }));
      }}
    />
  );
};
