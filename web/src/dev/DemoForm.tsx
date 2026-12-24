import { Stack, TextInput } from "@mantine/core";
import { useState } from "react";
import type { JSX } from "react";
import { FormActions } from "../ui/FormActions";
import { UnsavedGuard } from "../ui/UnsavedGuard";

export const DemoForm = (): JSX.Element => {
  const [stored, setStored] = useState("Testo di esempio");
  const [text, setText] = useState(stored);
  const [saved, setSaved] = useState(false);
  const changed = text !== stored;

  return (
    <form
      onSubmit={(event) => {
        event.preventDefault();
        setStored(text);
        setSaved(true);
      }}
    >
      <Stack gap="sm" maw="30rem">
        <TextInput
          label="Campo di prova"
          value={text}
          onChange={(event) => {
            setSaved(false);
            setText(event.currentTarget.value);
          }}
        />
        <FormActions
          changed={changed}
          saving={false}
          saved={saved && !changed}
          onDiscard={() => {
            setText(stored);
          }}
        />
        <UnsavedGuard unsaved={changed} />
      </Stack>
    </form>
  );
};
