import { useMutation } from "@tanstack/react-query";
import { use } from "react";
import { useTranslation } from "react-i18next";
import { errorMessage } from "../api/errorMessage";
import { useRefreshDocuments } from "../documents/useRefreshDocuments";
import { useStoreDocument } from "../documents/useStoreDocument";
import { AnnounceContext } from "../ui/announce";
import { useRowDialog } from "../ui/useRowDialog";
import { orderNumber, ORDERS_KEY } from "./order";
import { changeOrderState, ORDER_STATE_ACTIONS } from "./orderActions";
import type { OrderStateAction } from "./orderActions";

type OrderRowActions = {
  opened: { id: number; action: OrderStateAction } | null;
  busy: boolean;
  failure: string | null;
  choose: (id: number, action: OrderStateAction) => void;
  confirm: () => void;
  close: () => void;
};

export const useOrderRowActions = (): OrderRowActions => {
  const { t } = useTranslation();
  const announce = use(AnnounceContext);
  const refresh = useRefreshDocuments();
  const store = useStoreDocument(ORDERS_KEY);
  const { opened, open, close } = useRowDialog<OrderStateAction>();
  const change = useMutation({
    mutationFn: ({ id, action }: { id: number; action: OrderStateAction }) =>
      changeOrderState(id, action),
    onSuccess: async (order, { action }) => {
      close();
      await store(order);
      announce(t(ORDER_STATE_ACTIONS[action].doneKey, { number: orderNumber(order) }));
    },
    onError: (_error, { id, action }) => {
      refresh();
      open(id, action);
    },
  });

  return {
    opened,
    busy: change.isPending,
    failure: change.error === null ? null : errorMessage(change.error),
    choose: (id, action) => {
      if (change.isPending) {
        return;
      }
      change.reset();
      if (ORDER_STATE_ACTIONS[action].confirm === null) {
        change.mutate({ id, action });
      } else {
        open(id, action);
      }
    },
    confirm: () => {
      if (opened !== null) {
        change.mutate(opened);
      }
    },
    close,
  };
};
