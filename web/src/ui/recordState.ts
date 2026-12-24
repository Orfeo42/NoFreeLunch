import type { QueryKey } from "@tanstack/react-query";

export const CREATED_STATE = "record-created";

export const NEW_ID = "new";

export const recordKey = (listKey: QueryKey, id: string): QueryKey => [...listKey, "detail", id];
