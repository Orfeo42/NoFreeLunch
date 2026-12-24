import { useQueryClient } from "@tanstack/react-query";
import { INVOICE_LIST_KEY } from "../invoices/invoice";
import { ORDERS_KEY } from "../orders/order";
import { STOCK_KEY } from "../stock/queryKeys";

export const useRefreshDocuments = (): (() => void) => {
  const queryClient = useQueryClient();
  return () => {
    void queryClient.invalidateQueries({ queryKey: ORDERS_KEY });
    void queryClient.invalidateQueries({ queryKey: INVOICE_LIST_KEY });
    void queryClient.invalidateQueries({ queryKey: STOCK_KEY });
  };
};
