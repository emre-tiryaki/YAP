import { ApiError } from "../api/client";
import type { TranslationKey } from "../hooks/useTranslate";

const keys: Record<string, TranslationKey> = {
  forbidden: "admin.forbidden",
  role_in_use: "admin.error.roleInUse",
  last_owner: "admin.error.lastOwner",
  access_list_excludes_self: "access.error.excludesSelf",
};

// The text for a failed workspace-administration request.
export function adminErrorKey(error: unknown): TranslationKey {
  return (error instanceof ApiError && keys[error.message]) || "common.error";
}
