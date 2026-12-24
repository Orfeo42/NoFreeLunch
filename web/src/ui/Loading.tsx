import { Skeleton, Stack } from "@mantine/core";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";

const DEFAULT_LINES = 4;
const LINE_HEIGHT = 20;

type Props = {
  lines?: number;
};

export const Loading = ({ lines = DEFAULT_LINES }: Props): JSX.Element => {
  const { t } = useTranslation();

  return (
    <Stack gap="sm" role="status" aria-label={t("common.loading")}>
      {Array.from({ length: lines }, (_, index) => (
        <Skeleton key={`line-${String(index)}`} height={LINE_HEIGHT} />
      ))}
    </Stack>
  );
};
