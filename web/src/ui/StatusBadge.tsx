import { Badge } from "@mantine/core";
import {
  IconAlertOctagon,
  IconAlertTriangle,
  IconCircle,
  IconCircleCheck,
  IconInfoCircle,
} from "@tabler/icons-react";
import type { Icon } from "@tabler/icons-react";
import type { JSX } from "react";
import classes from "./StatusBadge.module.css";

const ICON_SIZE = 16;

export type StatusTone = "neutral" | "info" | "success" | "warning" | "danger";

const ICONS: Record<StatusTone, Icon> = {
  neutral: IconCircle,
  info: IconInfoCircle,
  success: IconCircleCheck,
  warning: IconAlertTriangle,
  danger: IconAlertOctagon,
};

type Props = {
  label: string;
  tone: StatusTone;
};

export const StatusBadge = ({ label, tone }: Props): JSX.Element => {
  const ToneIcon = ICONS[tone];

  return (
    <Badge
      className={classes.badge}
      variant="default"
      data-tone={tone}
      leftSection={<ToneIcon size={ICON_SIZE} className={classes[tone]} aria-hidden />}
    >
      {label}
    </Badge>
  );
};
