export const ROW_ACTIONS_ATTRIBUTE = "data-row-actions";

export const rowActionButtons = (): HTMLElement[] => [
  ...document.querySelectorAll<HTMLElement>(`[${ROW_ACTIONS_ATTRIBUTE}]`),
];

export const focusRowActions = (id: number): void => {
  const button = document.querySelector<HTMLElement>(`[${ROW_ACTIONS_ATTRIBUTE}="${String(id)}"]`);
  (button ?? document.querySelector("main"))?.focus();
};
