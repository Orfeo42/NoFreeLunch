import type { components } from "../api/schema";

export type Overview = components["schemas"]["Overview"];

export const CHART_HEIGHT = 300;
export const OVERVIEW_KEY = ["overview"] as const;
