import { Alert, Box, Button, FileButton, Group, Image, Text } from "@mantine/core";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { IconAlertCircle } from "@tabler/icons-react";
import { useRef, useState } from "react";
import type { JSX } from "react";
import { useTranslation } from "react-i18next";
import { api, ApiError } from "../api/client";
import { errorMessage } from "../api/errorMessage";
import { fieldErrors } from "../api/fieldErrors";
import type { components } from "../api/schema";
import { ConfirmButton } from "../ui/ConfirmButton";
import { TitledCard } from "../ui/TitledCard";
import { COMPANY_KEY } from "./queryKeys";

const LOGO_TYPES: readonly string[] = ["image/png", "image/jpeg"];
const MAX_LOGO_BYTES = 1_048_576;
const PREVIEW_HEIGHT = 160;

type Company = components["schemas"]["Company"];

type Props = {
  logoVersion: string;
};

export const LogoCard = ({ logoVersion }: Props): JSX.Element => {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const [refused, setRefused] = useState<"wrongType" | "tooLarge" | null>(null);
  const [unreadable, setUnreadable] = useState<string | null>(null);
  const resetPicker = useRef<() => void>(null);
  const picker = useRef<HTMLButtonElement>(null);

  const showLogo = async (company: Company): Promise<void> => {
    await queryClient.cancelQueries({ queryKey: COMPANY_KEY });
    queryClient.setQueryData<Company>(COMPANY_KEY, (current) =>
      current === undefined ? current : { ...current, logo_version: company.logo_version },
    );
    void queryClient.invalidateQueries({ queryKey: COMPANY_KEY });
  };

  const upload = useMutation({
    mutationFn: async (file: File) => {
      const bytes = await file.arrayBuffer();
      const { data, response } = await api.PUT("/api/v1/company/logo", {
        body: "",
        bodySerializer: () => bytes,
        headers: { "Content-Type": file.type },
      });
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
    onSuccess: async (company) => {
      setUnreadable(null);
      await showLogo(company);
    },
  });

  const remove = useMutation({
    mutationFn: async () => {
      const { data, response } = await api.DELETE("/api/v1/company/logo");
      if (data === undefined) {
        throw new ApiError(response.status, null);
      }
      return data;
    },
    onSuccess: async (company) => {
      await showLogo(company);
      picker.current?.focus();
    },
  });

  const choose = (file: File | null): void => {
    resetPicker.current?.();
    if (file === null) {
      return;
    }
    upload.reset();
    remove.reset();
    if (!LOGO_TYPES.includes(file.type)) {
      setRefused("wrongType");
      return;
    }
    if (file.size > MAX_LOGO_BYTES) {
      setRefused("tooLarge");
      return;
    }
    setRefused(null);
    upload.mutate(file);
  };

  const present = logoVersion !== "";
  const damaged = present && unreadable === logoVersion ? t("companyPage.logoDamaged") : null;
  const failure = upload.error ?? remove.error;
  const rejected = Object.values(fieldErrors(failure));
  const serverMessage = rejected.length === 0 ? errorMessage(failure) : rejected.join(" ");
  const message =
    refused === null ? (failure === null ? damaged : serverMessage) : t(`companyPage.${refused}`);

  return (
    <TitledCard title={t("companyPage.logo")}>
      {!present ? (
        <Text c="dimmed">{t("companyPage.noLogo")}</Text>
      ) : damaged === null ? (
        <Box bg="gray.1" p="md" bdrs="md">
          <Image
            src={`/api/v1/company/logo?v=${encodeURIComponent(logoVersion)}`}
            alt={t("companyPage.logoAlt")}
            h={PREVIEW_HEIGHT}
            fit="contain"
            onError={() => {
              setUnreadable(logoVersion);
            }}
          />
        </Box>
      ) : null}
      <Text size="sm" c="dimmed">
        {t("companyPage.logoHelp")}
      </Text>
      {message === null ? null : (
        <Alert color="red" icon={<IconAlertCircle aria-hidden />}>
          {message}
        </Alert>
      )}
      <Group gap="sm">
        <FileButton resetRef={resetPicker} accept={LOGO_TYPES.join(",")} onChange={choose}>
          {(props) => (
            <Button
              {...props}
              ref={picker}
              variant="default"
              loading={upload.isPending}
              disabled={remove.isPending}
            >
              {t(present ? "companyPage.replaceLogo" : "companyPage.uploadLogo")}
            </Button>
          )}
        </FileButton>
        {present ? (
          <ConfirmButton
            danger
            label={t("companyPage.removeLogo")}
            title={t("companyPage.removeLogoTitle")}
            message={t("companyPage.removeLogoMessage")}
            loading={remove.isPending}
            disabled={upload.isPending}
            onConfirm={() => {
              setRefused(null);
              upload.reset();
              remove.mutate();
            }}
          />
        ) : null}
      </Group>
    </TitledCard>
  );
};
