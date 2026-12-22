import { useState } from "react";
import { FiUsers } from "react-icons/fi";
import { useNavigate } from "react-router";
import { useCurrentWorkspace } from "../hooks/useCurrentWorkspace";
import {
  useLeaveWorkspace,
  useMembers,
  useRemoveMember,
  useUpdateMemberRole,
} from "../hooks/useMembers";
import { useRoles } from "../hooks/useRoles";
import { pushInfoToast } from "../hooks/useToasts";
import { useTranslate } from "../hooks/useTranslate";
import type { Member } from "../types/member";
import { adminErrorKey } from "../util/adminError";
import { PERM } from "../util/permissions";
import { AdminQueryState } from "./AdminQueryState";
import { Button } from "./Button";
import { ConfirmDialog } from "./ConfirmDialog";
import { EmptyState } from "./EmptyState";
import { SettingsGroup } from "./SettingsGroup";

export function SettingsMembers() {
  const t = useTranslate();
  const navigate = useNavigate();
  const members = useMembers();
  const roles = useRoles();
  const workspace = useCurrentWorkspace();
  const updateRole = useUpdateMemberRole();
  const remove = useRemoveMember();
  const leave = useLeaveWorkspace();
  const [toRemove, setToRemove] = useState<Member | null>(null);
  const [isLeaving, setIsLeaving] = useState(false);
  const canManage = workspace.can(PERM.memberManage);
  const myId = workspace.current?.membershipId;
  const roleOptions = roles.data ?? [];

  function fail(error: unknown) {
    pushInfoToast(t("settings.members"), t(adminErrorKey(error)));
  }

  return (
    <div className="flex flex-col gap-6">
      <AdminQueryState query={members}>
        {members.data?.length === 0 ? (
          <EmptyState
            icon={FiUsers}
            title={t("members.empty")}
            description={t("members.empty.description")}
          />
        ) : (
          <SettingsGroup>
            {members.data?.map((member) => {
              const isMe = member.id === myId;
              const isOwnerMember =
                roleOptions.find((r) => r.id === member.roleId)?.systemKey ===
                "owner";
              return (
                <div
                  key={member.id}
                  className="flex items-center gap-4 px-5 py-3"
                >
                  <p className="min-w-0 flex-1 truncate text-sm font-medium text-fg">
                    {member.displayName}
                    {isMe && (
                      <span className="ml-2 text-xs font-normal text-fg-subtle">
                        ({t("members.you")})
                      </span>
                    )}
                  </p>
                  {canManage ? (
                    <select
                      aria-label={t("members.role").replace(
                        "{name}",
                        member.displayName,
                      )}
                      value={member.roleId}
                      // Only an owner can change an owner's role.
                      disabled={
                        updateRole.isPending ||
                        (isOwnerMember && !workspace.isOwner)
                      }
                      onChange={(event) =>
                        updateRole.mutate(
                          { id: member.id, roleId: event.target.value },
                          { onError: fail },
                        )
                      }
                      className="rounded-md border border-line bg-layer-2 px-2 py-1 text-body-xs disabled:opacity-60"
                    >
                      {roleOptions.map((role) => (
                        <option
                          key={role.id}
                          value={role.id}
                          disabled={
                            role.systemKey === "owner" && !workspace.isOwner
                          }
                        >
                          {role.name}
                        </option>
                      ))}
                    </select>
                  ) : (
                    <span className="text-body-xs text-fg-muted">
                      {member.roleName}
                    </span>
                  )}
                  {isMe ? (
                    <Button
                      variant="secondary"
                      onClick={() => setIsLeaving(true)}
                    >
                      {t("members.leave")}
                    </Button>
                  ) : (
                    canManage && (
                      <Button
                        variant="ghost"
                        aria-label={t("members.remove").replace(
                          "{name}",
                          member.displayName,
                        )}
                        onClick={() => setToRemove(member)}
                      >
                        {t("members.remove.confirm")}
                      </Button>
                    )
                  )}
                </div>
              );
            })}
          </SettingsGroup>
        )}
      </AdminQueryState>

      <ConfirmDialog
        isOpen={toRemove !== null}
        title={t("members.remove.title")}
        message={t("members.remove.message").replace(
          "{name}",
          toRemove?.displayName ?? "",
        )}
        confirmLabel={t("members.remove.confirm")}
        isPending={remove.isPending}
        isError={remove.isError}
        errorMessage={t(adminErrorKey(remove.error))}
        onConfirm={() =>
          toRemove &&
          remove.mutate(toRemove.id, {
            onSuccess: () => setToRemove(null),
            onError: fail,
          })
        }
        onClose={() => {
          remove.reset();
          setToRemove(null);
        }}
      />
      <ConfirmDialog
        isOpen={isLeaving}
        title={t("members.leave.title")}
        message={t("members.leave.message")}
        confirmLabel={t("members.leave")}
        isPending={leave.isPending}
        isError={leave.isError}
        errorMessage={t(adminErrorKey(leave.error))}
        onConfirm={() =>
          leave.mutate(undefined, {
            onSuccess: () => navigate("/"),
            onError: fail,
          })
        }
        onClose={() => {
          leave.reset();
          setIsLeaving(false);
        }}
      />
    </div>
  );
}
