import { useQuery } from "@tanstack/react-query";
import { getSyncStatus } from "../api/client";

// Events (useServerEvents) refresh this; the poll is a fallback.
export function useSyncStatus() {
  return useQuery({
    queryKey: ["sync"],
    queryFn: getSyncStatus,
    refetchInterval: 30_000,
  });
}
