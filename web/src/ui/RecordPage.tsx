import { Button } from "@mantine/core";
import { useDocumentTitle } from "@mantine/hooks";
import { useQuery } from "@tanstack/react-query";
import type { QueryKey, UseQueryResult } from "@tanstack/react-query";
import { useState } from "react";
import type { JSX, ReactNode } from "react";
import { Link, NavigationType, useLocation, useNavigationType, useParams } from "react-router";
import { ApiError } from "../api/client";
import { APP_NAME } from "../appName";
import { EmptyState } from "./EmptyState";
import { QueryState } from "./QueryState";
import { CREATED_STATE, NEW_ID, recordKey } from "./recordState";
import { parseWholeNumber } from "./wholeNumber";

const NOT_FOUND = 404;

type Props<T> = {
  listKey: QueryKey;
  listPath: string;
  listTitle: string;
  newTitle: string;
  newRecord: T;
  load: (id: number, signal: AbortSignal) => Promise<T>;
  nameOf: (record: T) => string;
  notFoundIcon: ReactNode;
  notFoundTitle: string;
  notFoundText: string;
  backLabel: string;
  children: (record: T, query: UseQueryResult<T>) => ReactNode;
};

const Record = <T,>({
  id,
  listKey,
  listPath,
  listTitle,
  newTitle,
  newRecord,
  load,
  nameOf,
  notFoundIcon,
  notFoundTitle,
  notFoundText,
  backLabel,
  children,
}: Props<T> & { id: string }): JSX.Element => {
  const creating = id === NEW_ID;
  const number = parseWholeNumber(id) ?? 0;
  const record = useQuery({
    queryKey: recordKey(listKey, id),
    queryFn: async ({ signal }) => (creating ? newRecord : await load(number, signal)),
    enabled: creating || number > 0,
    initialData: creating ? newRecord : undefined,
    staleTime: creating ? Infinity : 0,
    gcTime: creating ? 0 : undefined,
  });
  const missing =
    (!creating && number <= 0) ||
    (record.data === undefined &&
      record.error instanceof ApiError &&
      record.error.status === NOT_FOUND);
  const loaded = record.data === undefined ? undefined : nameOf(record.data);
  const name = creating ? newTitle : loaded;
  const title = missing ? notFoundTitle : name;
  const documentTitle = [title, listTitle, APP_NAME].filter(Boolean).join(" · ");
  useDocumentTitle(documentTitle);

  if (missing) {
    return (
      <EmptyState
        icon={notFoundIcon}
        title={notFoundTitle}
        text={notFoundText}
        action={
          <Button component={Link} to={listPath} variant="default">
            {backLabel}
          </Button>
        }
      />
    );
  }

  return <QueryState query={record}>{(data) => children(data, record)}</QueryState>;
};

export const RecordPage = <T,>(props: Props<T>): JSX.Element => {
  const { id = "" } = useParams();
  const location = useLocation();
  const navigationType = useNavigationType();
  const [shown, setShown] = useState({ id, generation: 0 });
  if (shown.id !== id) {
    const created =
      shown.id === NEW_ID &&
      location.state === CREATED_STATE &&
      navigationType === NavigationType.Replace;
    setShown({ id, generation: created ? shown.generation : shown.generation + 1 });
  }

  return <Record key={shown.generation} {...props} id={id} />;
};
