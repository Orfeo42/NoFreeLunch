import { useQueryClient } from "@tanstack/react-query";
import type { QueryKey } from "@tanstack/react-query";
import type { Invoice } from "../invoices/invoice";
import type { Order } from "../orders/order";
import { recordKey } from "../ui/recordState";
import { useRefreshDocuments } from "./useRefreshDocuments";

export const useStoreDocument = (
  listKey: QueryKey,
): ((changed: Invoice | Order) => Promise<void>) => {
  const queryClient = useQueryClient();
  const refresh = useRefreshDocuments();
  return async (changed) => {
    const queryKey = recordKey(listKey, String(changed.id));
    await queryClient.cancelQueries({ queryKey });
    queryClient.setQueryData(queryKey, changed);
    refresh();
  };
};
