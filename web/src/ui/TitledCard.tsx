import { Card, Stack, Title } from "@mantine/core";
import { useId } from "react";
import type { JSX, ReactNode } from "react";

type Props = {
  title: string;
  children: ReactNode;
};

export const TitledCard = ({ title, children }: Props): JSX.Element => {
  const titleId = useId();

  return (
    <Card component="section" withBorder radius="md" padding="lg" aria-labelledby={titleId}>
      <Stack gap="md">
        <Title order={3} id={titleId}>
          {title}
        </Title>
        {children}
      </Stack>
    </Card>
  );
};
