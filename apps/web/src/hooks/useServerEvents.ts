import { useQueryClient } from "@tanstack/react-query";
import { useEffect } from "react";

// Listens to the backend's event stream (EventSource reconnects by itself)
// and refreshes what changed.
export function useServerEvents() {
  const queryClient = useQueryClient();
  useEffect(() => {
    const source = new EventSource("/api/events");
    source.addEventListener("changed", (event) => {
      try {
        const { ws } = JSON.parse((event as MessageEvent<string>).data) as {
          ws: string;
        };
        void queryClient.invalidateQueries({ queryKey: ["w", ws] });
        void queryClient.invalidateQueries({ queryKey: ["workspaces"] });
      } catch {
        // A malformed event is ignored; the next one or the poll catches up.
      }
    });
    source.addEventListener("status", () => {
      void queryClient.invalidateQueries({ queryKey: ["sync"] });
    });
    return () => source.close();
  }, [queryClient]);
}
