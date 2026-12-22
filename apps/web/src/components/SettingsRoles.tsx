import { useState, type FormEvent } from "react";
import { FiShield } from "react-icons/fi";
import { useCurrentWorkspace } from "../hooks/useCurrentWorkspace";
import {
  useCreateRole,
  useDeleteRole,
  useRoles,
  useUpdateRole,
} from "../hooks/useRoles";
import { pushInfoToast } from "../hooks/useToasts";
import { useTranslate, type TranslationKey } from "../hooks/useTranslate";
import type { Role } from "../types/role";
import { adminErrorKey } from "../util/adminError";
import { PERMISSION_GROUPS, PERM } from "../util/permissions";
import { AdminQueryState } from "./AdminQueryState";
import { Button } from "./Button";
import { ConfirmDialog } from "./ConfirmDialog";
import { EmptyState } from "./EmptyState";
import { SettingsGroup } from "./SettingsGroup";

export function SettingsRoles() {
  const t = useTranslate();
  const roles = useRoles();
  const workspace = useCurrentWorkspace();
  const create = useCreateRole();
  const remove = useDeleteRole();
  const [name, setName] = useState("");
  const [toDelete, setToDelete] = useState<Role | null>(null);
  const canManage = workspace.can(PERM.roleManage);

  function fail(error: unknown) {
    pushInfoToast(t("settings.roles"), t(adminErrorKey(error)));
  }

  function handleCreate(event: FormEvent) {
    event.preventDefault();
    create.mutate(
      { name: name.trim(), permissions: [] },
      { onSuccess: () => setName(""), onError: fail },
    );
  }

  return (
    <div className="flex flex-col gap-6">
      {canManage && (
        <form onSubmit={handleCreate} className="flex items-center gap-2">
          <input
            value={name}
            onChange={(event) => setName(event.target.value)}
            placeholder={t("roles.new")}
            aria-label={t("roles.name")}
            maxLength={100}
            className="min-w-0 flex-1 rounded-md border border-line bg-layer-2 px-3 py-1.5 text-sm"
          />
          <Button
            type="submit"
            variant="primary"
            disabled={create.isPending || name.trim() === ""}
          >
            {t("roles.create")}
          </Button>
        </form>
      )}
      <AdminQueryState query={roles}>
        {roles.data?.length === 0 ? (
          <EmptyState icon={FiShield} title={t("roles.empty")} compact />
        ) : (
          roles.data?.map((role) => (
            <RoleEditor
              key={role.id}
              role={role}
              canManage={canManage}
              onDelete={() => setToDelete(role)}
              onError={fail}
            />
          ))
        )}
      </AdminQueryState>

      <ConfirmDialog
        isOpen={toDelete !== null}
        title={t("roles.delete.title")}
        message={t("roles.delete.message").replace(
          "{name}",
          toDelete?.name ?? "",
        )}
        confirmLabel={t("common.delete")}
        isPending={remove.isPending}
        isError={remove.isError}
        errorMessage={t(adminErrorKey(remove.error))}
        onConfirm={() =>
          toDelete &&
          remove.mutate(toDelete.id, {
            onSuccess: () => setToDelete(null),
            onError: fail,
          })
        }
        onClose={() => {
          remove.reset();
          setToDelete(null);
        }}
      />
    </div>
  );
}

function RoleEditor({
  role,
  canManage,
  onDelete,
  onError,
}: {
  role: Role;
  canManage: boolean;
  onDelete: () => void;
  onError: (error: unknown) => void;
}) {
  const t = useTranslate();
  const update = useUpdateRole();
  const [draft, setDraft] = useState(role.name);
  const isOwnerRole = role.systemKey === "owner";
  const readOnly = isOwnerRole || !canManage;

  function rename() {
    const name = draft.trim();
    if (name === "" || name === role.name) return setDraft(role.name);
    update.mutate(
      { id: role.id, input: { name } },
      { onError: (e) => (setDraft(role.name), onError(e)) },
    );
  }

  function toggle(permission: string, checked: boolean) {
    const permissions = checked
      ? [...role.permissions, permission]
      : role.permissions.filter((p) => p !== permission);
    update.mutate({ id: role.id, input: { permissions } }, { onError });
  }

  return (
    <SettingsGroup>
      <div className="flex items-center gap-3 px-5 py-3">
        <input
          value={draft}
          onChange={(event) => setDraft(event.target.value)}
          onBlur={rename}
          onKeyDown={(event) =>
            event.key === "Enter" && event.currentTarget.blur()
          }
          disabled={readOnly}
          maxLength={100}
          aria-label={t("roles.name")}
          className="min-w-0 flex-1 rounded-md border border-transparent bg-transparent px-2 py-1 text-sm font-medium text-fg enabled:border-line"
        />
        {role.systemKey && (
          <span className="text-caption text-fg-subtle">
            {t("roles.system")}
          </span>
        )}
        {!isOwnerRole && canManage && (
          <Button
            variant="ghost"
            aria-label={t("roles.delete").replace("{name}", role.name)}
            onClick={onDelete}
          >
            {t("common.delete")}
          </Button>
        )}
      </div>
      {isOwnerRole && (
        <p className="px-5 py-3 text-xs text-fg-subtle">
          {t("roles.owner.readonly")}
        </p>
      )}
      <div
        role="group"
        aria-label={t("roles.permissions").replace("{name}", role.name)}
        className="grid gap-4 px-5 py-3 sm:grid-cols-2"
      >
        {PERMISSION_GROUPS.map((group) => (
          <fieldset key={group.area} className="flex flex-col gap-1">
            <legend className="mb-1 text-xs font-semibold tracking-wide text-fg-subtle uppercase">
              {t(`permission.area.${group.area}` as TranslationKey)}
            </legend>
            {group.permissions.map((permission) => (
              <label
                key={permission}
                className="flex items-center gap-2 text-body-xs text-fg"
              >
                <input
                  type="checkbox"
                  checked={isOwnerRole || role.permissions.includes(permission)}
                  disabled={readOnly || update.isPending}
                  onChange={(event) => toggle(permission, event.target.checked)}
                />
                {t(`permission.${permission}` as TranslationKey)}
              </label>
            ))}
          </fieldset>
        ))}
      </div>
    </SettingsGroup>
  );
}
