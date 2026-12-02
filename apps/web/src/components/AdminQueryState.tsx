import type { ReactNode } from "react";
import { useTranslate } from "../hooks/useTranslate";
import { adminErrorKey } from "../util/adminError";
import { Skeleton } from "./Skeleton";

// Skeleton while loading, the error text (or "no permission") on failure,
// else the children.
export function AdminQueryState({
  query,
  children,
}: {
  query: { isLoading: boolean; isError: boolean; error: unknown };
  children: ReactNode;
}) {
  const t = useTranslate();
  if (query.isLoading)
    return (
      <div className="flex flex-col gap-2" data-testid="admin-skeleton">
        <Skeleton className="h-10" />
        <Skeleton className="h-10" />
      </div>
    );
  if (query.isError)
    return (
      <p role="alert" className="text-body-xs text-danger">
        {t(adminErrorKey(query.error))}
      </p>
    );
  return <>{children}</>;
}
