import { useState } from "react";
import { ApiError } from "../api/client";
import { useResolveLogin, useServerAccount } from "../hooks/useServerAccount";
import { useTranslate } from "../hooks/useTranslate";
import { serverErrorKey } from "../util/serverError";
import { Button } from "./Button";
import { Dialog } from "./Dialog";
import { FormError } from "./FormError";

// Shown while a login waits for the user to decide what happens to the
// personal data already on this device.
export function LoginResolveDialog() {
  const t = useTranslate();
  const info = useServerAccount();
  const resolve = useResolveLogin();
  // Set after "replace": the old data was archived there.
  const [backupPath, setBackupPath] = useState<string | null>(null);
  const [isDone, setIsDone] = useState(false);

  const error = resolve.error;
  const failedBackup =
    error instanceof ApiError && error.message === "merge_failed"
      ? String(error.body.backup_path ?? "")
      : null;
  let errorText: string | null = null;
  if (error)
    errorText = t(
      failedBackup !== null
        ? "login.resolve.mergeFailed"
        : (serverErrorKey(error) ?? "common.error"),
    );

  function choose(mode: "merge" | "replace") {
    resolve.mutate(mode, {
      onSuccess: (result) => {
        setBackupPath(mode === "replace" ? result.backupPath || null : null);
        setIsDone(true);
      },
    });
  }

  const open = (info.data?.needsResolve ?? false) || isDone;
  if (isDone)
    return (
      <Dialog
        open={open}
        onClose={() => setIsDone(false)}
        title={t("login.resolve.title")}
        footer={
          <Button onClick={() => setIsDone(false)}>{t("common.close")}</Button>
        }
      >
        <p className="text-body-xs text-fg">{t("login.resolve.done")}</p>
        {backupPath && (
          <p className="mt-2 text-body-xs break-all text-fg-muted">
            {t("login.resolve.backup")} <code>{backupPath}</code>
          </p>
        )}
      </Dialog>
    );

  return (
    <Dialog open={open} onClose={() => {}} title={t("login.resolve.title")}>
      <div className="flex flex-col gap-4">
        <p className="text-body-xs text-fg-muted">{t("login.resolve.intro")}</p>
        <div className="flex flex-col gap-2">
          <Button
            variant="primary"
            loading={resolve.isPending}
            onClick={() => choose("merge")}
          >
            {t("login.resolve.merge")}
          </Button>
          <p className="text-caption text-fg-subtle">
            {t("login.resolve.merge.hint")}
          </p>
          <Button loading={resolve.isPending} onClick={() => choose("replace")}>
            {t("login.resolve.replace")}
          </Button>
          <p className="text-caption text-fg-subtle">
            {t("login.resolve.replace.hint")}
          </p>
        </div>
        <FormError message={errorText} />
        {failedBackup && (
          <p className="text-body-xs break-all text-fg-muted">
            {t("login.resolve.backup")} <code>{failedBackup}</code>
          </p>
        )}
      </div>
    </Dialog>
  );
}
