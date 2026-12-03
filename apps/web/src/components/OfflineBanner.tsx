import { FiWifiOff } from "react-icons/fi";
import { useCurrentWorkspace } from "../hooks/useCurrentWorkspace";
import { useTranslate } from "../hooks/useTranslate";

// A team workspace cannot be changed without a connection to the server.
export function OfflineBanner() {
  const t = useTranslate();
  const { isOffline } = useCurrentWorkspace();
  if (!isOffline) return null;
  return (
    <div
      role="status"
      className="flex shrink-0 items-center gap-2 border-b border-line bg-layer-2 px-4 py-1.5 text-body-xs text-fg-muted"
    >
      <FiWifiOff aria-hidden />
      {t("offline.banner")}
    </div>
  );
}
