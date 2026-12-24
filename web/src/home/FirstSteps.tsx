import { Anchor, Group, List, Stack, Text, ThemeIcon } from "@mantine/core";
import { IconCheck } from "@tabler/icons-react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import { NEW_ID } from "../ui/recordState";
import { TitledCard } from "../ui/TitledCard";
import type { Overview } from "./overview";

const ICON_SIZE = 16;
const MARK_SIZE = 28;

type Props = {
  setup: Overview["setup"];
};

export const FirstSteps = ({ setup }: Props): JSX.Element => {
  const { t } = useTranslation();
  const steps = [
    {
      key: "company",
      done: setup.company,
      links: [{ path: "/settings/company", text: t("home.companyLink") }],
    },
    {
      key: "customer",
      done: setup.customers,
      links: [{ path: `/customers/${NEW_ID}`, text: t("home.customerLink") }],
    },
    {
      key: "product",
      done: setup.products,
      links: [{ path: `/products/${NEW_ID}`, text: t("home.productLink") }],
    },
    {
      key: "document",
      done: setup.figures,
      links: [
        { path: `/orders/${NEW_ID}`, text: t("home.orderLink") },
        { path: "/invoices", text: t("home.invoiceLink") },
        { path: "/cash-receipts", text: t("home.receiptsLink") },
      ],
    },
  ] as const;

  return (
    <TitledCard title={t("home.steps")}>
      <Text>{t(setup.figures ? "home.companyNeeded" : "home.stepsText")}</Text>
      <List type="ordered" listStyleType="none" spacing="md" withPadding={false}>
        {steps.map((step, index) => (
          <List.Item
            key={step.key}
            icon={
              <ThemeIcon
                variant={step.done ? "filled" : "default"}
                radius="xl"
                size={MARK_SIZE}
                aria-hidden
              >
                {step.done ? <IconCheck size={ICON_SIZE} /> : index + 1}
              </ThemeIcon>
            }
          >
            <Stack gap={4}>
              <Text fw={600}>{t(`home.${step.key}Step`)}</Text>
              <Group gap="md">
                <Text size="sm" c="dimmed">
                  {step.done ? t("home.done") : t("home.toDo")}
                </Text>
                {step.links.map((link) => (
                  <Anchor key={link.path} component={Link} to={link.path} underline="always">
                    {link.text}
                  </Anchor>
                ))}
              </Group>
            </Stack>
          </List.Item>
        ))}
      </List>
    </TitledCard>
  );
};
