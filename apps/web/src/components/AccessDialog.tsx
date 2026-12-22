import { useState } from "react";
import { useAccess, useSetAccess } from "../hooks/useAccess";
import { useAccessBlocked } from "../hooks/useAccessBlocked";
import { useTranslate } from "../hooks/useTranslate";
import type { AccessList } from "../types/access";
import { adminErrorKey } from "../util/adminError";
import { AccessEditor } from "./AccessEditor";
import { AdminQueryState } from "./AdminQueryState";
import { FormError } from "./FormError";
import { Modal } from "./Modal";
import { SubmitButton } from "./SubmitButton";

type AccessDialogProps = {
  isOpen: boolean;
  projectId: string;
  // Set for a plan's access list, unset for the project's.
  planId?: string;
  onClose: () => void;
};

// Loads the access list of a project or plan and saves it with PUT.
export function AccessDialog({
  isOpen,
  projectId,
  planId,
  onClose,
}: AccessDialogProps) {
  const t = useTranslate();
  const access = useAccess(projectId, planId, isOpen);
  return (
    <Modal isOpen={isOpen} title={t("access.title")} onClose={onClose}>
      <AdminQueryState query={access}>
        {access.data && (
          <AccessForm
            initial={access.data}
            projectId={projectId}
            planId={planId}
            onDone={onClose}
          />
        )}
      </AdminQueryState>
    </Modal>
  );
}

function AccessForm({
  initial,
  projectId,
  planId,
  onDone,
}: {
  initial: AccessList;
  projectId: string;
  planId?: string;
  onDone: () => void;
}) {
  const t = useTranslate();
  const save = useSetAccess(projectId, planId);
  const [value, setValue] = useState(initial);
  const blocked = useAccessBlocked(value);

  return (
    <form
      onSubmit={(event) => {
        event.preventDefault();
        save.mutate(value, { onSuccess: onDone });
      }}
      className="flex flex-col gap-3"
    >
      <AccessEditor value={value} onChange={setValue} />
      <FormError message={save.isError ? t(adminErrorKey(save.error)) : null} />
      <div>
        <SubmitButton disabled={save.isPending || blocked}>
          {t("common.save")}
        </SubmitButton>
      </div>
    </form>
  );
}
