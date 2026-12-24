import { Stack } from "@mantine/core";
import { useCallback, useMemo, useState } from "react";
import type { JSX } from "react";
import { UnsavedGuard } from "../ui/UnsavedGuard";
import type { FormSetting, Update } from "./formSetting";
import { SettingsSection } from "./SettingsSection";

type Props<K extends string, S extends string> = {
  settings: FormSetting<K, S>[];
  onSave: (updates: Update<K>[]) => Promise<void>;
};

export const SettingsForms = <K extends string, S extends string>({
  settings,
  onSave,
}: Props<K, S>): JSX.Element => {
  const [unsaved, setUnsaved] = useState<ReadonlySet<S>>(new Set());
  const sections = useMemo(() => {
    const groups = new Map<S, { title: string; items: FormSetting<K, S>[] }>();
    for (const setting of settings) {
      const items = groups.get(setting.section)?.items ?? [];
      groups.set(setting.section, { title: setting.sectionTitle, items: [...items, setting] });
    }
    return [...groups];
  }, [settings]);

  const onUnsavedChange = useCallback((section: S, changed: boolean) => {
    setUnsaved((current) => {
      const next = new Set(current);
      if (changed) {
        next.add(section);
      } else {
        next.delete(section);
      }
      return next;
    });
  }, []);

  return (
    <Stack gap="lg" maw="40rem">
      {sections.map(([section, { title, items }]) => (
        <SettingsSection
          key={section}
          section={section}
          title={title}
          settings={items}
          onSave={onSave}
          onUnsavedChange={onUnsavedChange}
        />
      ))}
      <UnsavedGuard unsaved={unsaved.size > 0} />
    </Stack>
  );
};
