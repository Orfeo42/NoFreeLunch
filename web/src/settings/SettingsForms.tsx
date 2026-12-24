import { Stack } from "@mantine/core";
import { useCallback, useMemo, useState } from "react";
import type { JSX } from "react";
import { UnsavedGuard } from "../ui/UnsavedGuard";
import type { Setting } from "./SettingField";
import { SettingsSection } from "./SettingsSection";

type Props = {
  settings: Setting[];
};

export const SettingsForms = ({ settings }: Props): JSX.Element => {
  const [unsaved, setUnsaved] = useState<ReadonlySet<Setting["section"]>>(new Set());
  const sections = useMemo(() => {
    const groups = new Map<Setting["section"], Setting[]>();
    for (const setting of settings) {
      groups.set(setting.section, [...(groups.get(setting.section) ?? []), setting]);
    }
    return [...groups];
  }, [settings]);

  const onUnsavedChange = useCallback((section: Setting["section"], changed: boolean) => {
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
      {sections.map(([section, items]) => (
        <SettingsSection
          key={section}
          section={section}
          settings={items}
          onUnsavedChange={onUnsavedChange}
        />
      ))}
      <UnsavedGuard unsaved={unsaved.size > 0} />
    </Stack>
  );
};
