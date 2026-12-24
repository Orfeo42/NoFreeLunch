import { SegmentedControl, useMantineColorScheme } from "@mantine/core";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";

const SCHEMES = ["auto", "light", "dark"] as const;

export const ColorSchemeControl = (): JSX.Element => {
  const { t } = useTranslation();
  const { colorScheme, setColorScheme } = useMantineColorScheme();

  return (
    <SegmentedControl
      fullWidth
      aria-label={t("colorScheme.label")}
      data={SCHEMES.map((value) => ({ value, label: t(`colorScheme.${value}`) }))}
      value={colorScheme}
      onChange={(value) => {
        const next = SCHEMES.find((scheme) => scheme === value);
        if (next !== undefined) {
          setColorScheme(next);
        }
      }}
    />
  );
};
