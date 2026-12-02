import { useState, type FormEvent } from "react";
import { FiUsers } from "react-icons/fi";
import { useCurrentWorkspace } from "../hooks/useCurrentWorkspace";
import { useMembers } from "../hooks/useMembers";
import {
  useCreateTeam,
  useDeleteTeam,
  useRemoveTeamMember,
  useRenameTeam,
  useSetTeamMember,
  useTeamMembers,
  useTeams,
} from "../hooks/useTeams";
import { pushInfoToast } from "../hooks/useToasts";
import { useTranslate } from "../hooks/useTranslate";
import type { Team, TeamRole } from "../types/team";
import { adminErrorKey } from "../util/adminError";
import { PERM } from "../util/permissions";
import { AdminQueryState } from "./AdminQueryState";
import { Button } from "./Button";
import { ConfirmDialog } from "./ConfirmDialog";
import { EmptyState } from "./EmptyState";
import { SettingsGroup } from "./SettingsGroup";

const selectClass =
  "rounded-md border border-line bg-layer-2 px-2 py-1 text-body-xs disabled:opacity-60";

export function SettingsTeams() {
  const t = useTranslate();
  const teams = useTeams();
  const workspace = useCurrentWorkspace();
  const create = useCreateTeam();
  const remove = useDeleteTeam();
  const [name, setName] = useState("");
  const [toDelete, setToDelete] = useState<Team | null>(null);
  const canManage = workspace.can(PERM.teamManage);

  function fail(error: unknown) {
    pushInfoToast(t("settings.teams"), t(adminErrorKey(error)));
  }

  function handleCreate(event: FormEvent) {
    event.preventDefault();
    create.mutate(name.trim(), { onSuccess: () => setName(""), onError: fail });
  }

  return (
    <div className="flex flex-col gap-6">
      {canManage && (
        <form onSubmit={handleCreate} className="flex items-center gap-2">
          <input
            value={name}
            onChange={(event) => setName(event.target.value)}
            placeholder={t("teams.new")}
            aria-label={t("teams.name")}
            maxLength={100}
            className="min-w-0 flex-1 rounded-md border border-line bg-layer-2 px-3 py-1.5 text-sm"
          />
          <Button
            type="submit"
            variant="primary"
            disabled={create.isPending || name.trim() === ""}
          >
            {t("teams.create")}
          </Button>
        </form>
      )}
      <AdminQueryState query={teams}>
        {teams.data?.length === 0 ? (
          <EmptyState
            icon={FiUsers}
            title={t("teams.empty")}
            description={t("teams.empty.description")}
          />
        ) : (
          teams.data?.map((team) => (
            <TeamEditor
              key={team.id}
              team={team}
              canManage={canManage}
              onDelete={() => setToDelete(team)}
              onError={fail}
            />
          ))
        )}
      </AdminQueryState>

      <ConfirmDialog
        isOpen={toDelete !== null}
        title={t("teams.delete.title")}
        message={t("teams.delete.message").replace(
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

function TeamEditor({
  team,
  canManage,
  onDelete,
  onError,
}: {
  team: Team;
  canManage: boolean;
  onDelete: () => void;
  onError: (error: unknown) => void;
}) {
  const t = useTranslate();
  const rename = useRenameTeam();
  const [draft, setDraft] = useState(team.name);

  function save() {
    const name = draft.trim();
    if (name === "" || name === team.name) return setDraft(team.name);
    rename.mutate(
      { id: team.id, name },
      { onError: (e) => (setDraft(team.name), onError(e)) },
    );
  }

  return (
    <SettingsGroup>
      <div className="flex items-center gap-3 px-5 py-3">
        <input
          value={draft}
          onChange={(event) => setDraft(event.target.value)}
          onBlur={save}
          onKeyDown={(event) =>
            event.key === "Enter" && event.currentTarget.blur()
          }
          disabled={!canManage}
          maxLength={100}
          aria-label={t("teams.rename").replace("{name}", team.name)}
          className="min-w-0 flex-1 rounded-md border border-transparent bg-transparent px-2 py-1 text-sm font-medium text-fg enabled:border-line"
        />
        {canManage && (
          <Button
            variant="ghost"
            aria-label={t("teams.delete").replace("{name}", team.name)}
            onClick={onDelete}
          >
            {t("common.delete")}
          </Button>
        )}
      </div>
      <TeamMembers team={team} canManage={canManage} onError={onError} />
    </SettingsGroup>
  );
}

function TeamMembers({
  team,
  canManage,
  onError,
}: {
  team: Team;
  canManage: boolean;
  onError: (error: unknown) => void;
}) {
  const t = useTranslate();
  const teamMembers = useTeamMembers(team.id);
  const members = useMembers();
  const setMember = useSetTeamMember(team.id);
  const removeMember = useRemoveTeamMember(team.id);
  const [toAdd, setToAdd] = useState("");
  const inTeam = new Set(teamMembers.data?.map((m) => m.membershipId));
  const candidates = members.data?.filter((m) => !inTeam.has(m.id)) ?? [];
  const label = (
    key: "teams.members" | "teams.members.role" | "teams.members.remove",
    name: string,
  ) => t(key).replace("{name}", name);

  return (
    <div
      role="group"
      aria-label={label("teams.members", team.name)}
      className="flex flex-col gap-2 px-5 py-3"
    >
      <AdminQueryState query={teamMembers}>
        {teamMembers.data?.length === 0 && (
          <p className="text-body-xs text-fg-subtle">
            {t("teams.members.empty")}
          </p>
        )}
        {teamMembers.data?.map((m) => (
          <div key={m.membershipId} className="flex items-center gap-3">
            <span className="min-w-0 flex-1 truncate text-body-xs text-fg">
              {m.displayName}
            </span>
            <select
              aria-label={label("teams.members.role", m.displayName)}
              value={m.role}
              disabled={!canManage}
              onChange={(event) =>
                setMember.mutate(
                  {
                    membershipId: m.membershipId,
                    role: event.target.value as TeamRole,
                  },
                  { onError },
                )
              }
              className={selectClass}
            >
              <option value="member">{t("teams.role.member")}</option>
              <option value="lead">{t("teams.role.lead")}</option>
            </select>
            {canManage && (
              <Button
                variant="ghost"
                aria-label={label("teams.members.remove", m.displayName)}
                onClick={() => removeMember.mutate(m.membershipId, { onError })}
              >
                {t("common.delete")}
              </Button>
            )}
          </div>
        ))}
      </AdminQueryState>
      {canManage && candidates.length > 0 && (
        <div className="flex items-center gap-2">
          <select
            aria-label={t("teams.members.choose")}
            value={toAdd}
            onChange={(event) => setToAdd(event.target.value)}
            className={selectClass}
          >
            <option value="">{t("teams.members.choose")}</option>
            {candidates.map((m) => (
              <option key={m.id} value={m.id}>
                {m.displayName}
              </option>
            ))}
          </select>
          <Button
            disabled={toAdd === "" || setMember.isPending}
            onClick={() =>
              setMember.mutate(
                { membershipId: toAdd, role: "member" },
                { onSuccess: () => setToAdd(""), onError },
              )
            }
          >
            {t("teams.members.add")}
          </Button>
        </div>
      )}
    </div>
  );
}
