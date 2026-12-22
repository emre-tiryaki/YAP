import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  getServerInfo,
  listDevices,
  loginServer,
  logoutServer,
  registerServer,
  resolveLogin,
  revokeDevice,
} from "../api/client";

export function useServerAccount() {
  return useQuery({ queryKey: ["server"], queryFn: getServerInfo });
}

// Logging in or out changes the workspace list and what the server holds.
function useRefreshAll() {
  const queryClient = useQueryClient();
  return () => queryClient.invalidateQueries();
}

export function useLogin() {
  const refresh = useRefreshAll();
  return useMutation({ mutationFn: loginServer, onSuccess: refresh });
}

export function useRegister() {
  const refresh = useRefreshAll();
  return useMutation({ mutationFn: registerServer, onSuccess: refresh });
}

export function useResolveLogin() {
  const refresh = useRefreshAll();
  return useMutation({ mutationFn: resolveLogin, onSuccess: refresh });
}

export function useLogout() {
  const refresh = useRefreshAll();
  return useMutation({ mutationFn: logoutServer, onSuccess: refresh });
}

export function useDevices(enabled: boolean) {
  return useQuery({
    queryKey: ["server", "devices"],
    queryFn: listDevices,
    enabled,
  });
}

export function useRevokeDevice() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: revokeDevice,
    onSuccess: () =>
      queryClient.invalidateQueries({ queryKey: ["server", "devices"] }),
  });
}
