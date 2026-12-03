import { useQuery } from "@tanstack/react-query";
import { useRef, useState } from "react";
import { listWorkspaces } from "../api/client";
import { useDateFormat } from "../hooks/useDateFormat";
import { useSyncStatus } from "../hooks/useSyncStatus";
import { useTranslate, type TranslationKey } from "../hooks/useTranslate";
import { Popover } from "./Popover";

const labels: Record<string, TranslationKey> = {
  ok: "sync.ok",
  syncing: "sync.syncing",
  offline: "sync.offline",
  logged_out: "sync.loggedOut",
};
const dots: Record<string, string> = {
  ok: "bg-green-500",
  syncing: "bg-blue-500",
  offline: "bg-amber-500",
  logged_out: "bg-amber-500",
};

export function SyncStatusBadge() {
  const t = useTranslate();
  const date = useDateFormat();
  const status = useSyncStatus().data;
  const names = useQuery({ queryKey: ["workspaces"], queryFn: listWorkspaces });
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLButtonElement>(null);
  if (!status || status.state === "off") return null;

  const rejected = status.workspaces.filter((w) => w.rejected.length > 0);
  const hasRejected = rejected.length > 0;
  const label = hasRejected ? t("sync.rejected") : t(labels[status.state]);
  const dot = hasRejected ? "bg-danger" : (dots[status.state] ?? "bg-gray-400");
  const body = (
    <>
      <span aria-hidden className={`size-2 shrink-0 rounded-full ${dot}`} />
      <span className="truncate">{label}</span>
    </>
  );
  const className =
    "flex shrink-0 items-center gap-1.5 rounded-md px-1.5 py-1 text-caption text-fg-subtle";

  if (!hasRejected)
    return (
      <span role="status" aria-label={t("sync.label")} className={className}>
        {body}
      </span>
    );

  return (
    <>
      <button
        ref={ref}
        type="button"
        aria-haspopup="dialog"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
        className={`${className} cursor-pointer text-danger hover:bg-layer-1-hover`}
      >
        {body}
      </button>
      <Popover open={open} onClose={() => setOpen(false)} anchorRef={ref}>
        <div className="flex max-h-80 flex-col gap-3 overflow-auto p-2">
          <p className="text-body-xs font-medium text-fg">
            {t("sync.rejected.title")}
          </p>
          {rejected.map((w) => (
            <div key={w.workspaceId}>
              <p className="text-caption font-medium text-fg-muted">
                {names.data?.find((n) => n.id === w.workspaceId)?.name ??
                  w.workspaceId}
              </p>
              <ul className="mt-1 flex flex-col gap-1">
                {w.rejected.map((row, i) => (
                  <li key={i} className="text-caption text-fg-subtle">
                    <code>{row.table}</code> · {row.reason} ·{" "}
                    {Number.isNaN(Date.parse(row.at))
                      ? row.at
                      : date.dateTime(new Date(row.at))}
                  </li>
                ))}
              </ul>
            </div>
          ))}
        </div>
      </Popover>
    </>
  );
}
