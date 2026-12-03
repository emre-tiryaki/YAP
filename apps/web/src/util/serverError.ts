import { MutationCache } from "@tanstack/react-query";
import { ApiError } from "../api/client";
import { pushInfoToast } from "../hooks/useToasts";
import { translate, type TranslationKey } from "../hooks/useTranslate";

const keys: Record<string, TranslationKey> = {
  invalid_credentials: "server.error.invalidCredentials",
  email_taken: "server.error.emailTaken",
  rate_limited: "server.error.rateLimited",
  server_unavailable: "server.error.unavailable",
  offline_read_only: "server.error.offline",
  login_required: "server.error.loginRequired",
};

// The text for a failed account or server request; null for other errors.
export function serverErrorKey(error: unknown): TranslationKey | null {
  return (error instanceof ApiError && keys[error.message]) || null;
}

// Any failed write to a team workspace says so in a toast; the form that
// sent it stays open because it only closes on success.
export function createMutationCache() {
  return new MutationCache({
    onError: (error) => {
      if (!(error instanceof ApiError)) return;
      if (error.message === "offline_read_only")
        pushInfoToast(translate("app.name"), translate("server.toast.offline"));
      else if (error.message === "server_unavailable")
        pushInfoToast(
          translate("app.name"),
          translate("server.toast.unavailable"),
        );
    },
  });
}
