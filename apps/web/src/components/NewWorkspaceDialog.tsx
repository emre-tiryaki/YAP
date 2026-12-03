import { useState, type FormEvent } from "react";
import { useNavigate } from "react-router";
import { useCreateWorkspace } from "../hooks/useCreateWorkspace";
import { useTranslate } from "../hooks/useTranslate";
import { serverErrorKey } from "../util/serverError";
import { Button } from "./Button";
import { Dialog } from "./Dialog";
import { FormError } from "./FormError";
import { TextInput } from "./TextInput";

export function NewWorkspaceDialog({
  open,
  onClose,
}: {
  open: boolean;
  onClose: () => void;
}) {
  const t = useTranslate();
  const navigate = useNavigate();
  const create = useCreateWorkspace();
  const [name, setName] = useState("");

  function submit(event: FormEvent) {
    event.preventDefault();
    const trimmed = name.trim();
    if (trimmed === "") return;
    create.mutate(trimmed, {
      onSuccess: (workspace) => {
        setName("");
        onClose();
        navigate(`/w/${workspace.id}/home`);
      },
    });
  }

  return (
    <Dialog open={open} onClose={onClose} title={t("workspace.new.title")}>
      <form onSubmit={submit} className="flex flex-col gap-3">
        <TextInput
          label={t("workspace.new.name")}
          value={name}
          maxLength={50}
          autoFocus
          onChange={(e) => setName(e.target.value)}
        />
        <FormError
          message={
            create.error
              ? t(serverErrorKey(create.error) ?? "common.error")
              : null
          }
        />
        <div className="flex justify-end">
          <Button
            type="submit"
            variant="primary"
            loading={create.isPending}
            disabled={name.trim() === ""}
          >
            {t("workspace.new.create")}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
