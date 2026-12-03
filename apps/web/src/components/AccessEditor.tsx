import { useAccessBlocked } from "../hooks/useAccessBlocked";
import { useCurrentWorkspace } from "../hooks/useCurrentWorkspace";
import { useRoles } from "../hooks/useRoles";
import { useTeams } from "../hooks/useTeams";
import { useTranslate } from "../hooks/useTranslate";
import type { AccessList } from "../types/access";
import { ViewToggle } from "./ViewToggle";

function toggle(ids: string[], id: string, on: boolean) {
  return on ? [...ids, id] : ids.filter((x) => x !== id);
}

// "Everyone / Restricted" plus the roles and teams that may see the item.
// Shown in team workspaces only; the caller disables saving with
// useAccessBlocked(value).
export function AccessEditor({
  value,
  onChange,
}: {
  value: AccessList;
  onChange: (next: AccessList) => void;
}) {
  const t = useTranslate();
  const { isTeam } = useCurrentWorkspace();
  const roles = useRoles();
  const teams = useTeams();
  const blocked = useAccessBlocked(value);
  if (!isTeam) return null;

  return (
    <fieldset className="flex flex-col gap-2">
      <legend className="mb-1 text-sm text-gray-700">
        {t("access.title")}
      </legend>
      <ViewToggle
        label={t("access.title")}
        value={value.restricted ? "restricted" : "everyone"}
        onChange={(view) =>
          onChange({ ...value, restricted: view === "restricted" })
        }
        options={[
          { view: "everyone", label: t("access.everyone") },
          { view: "restricted", label: t("access.restricted") },
        ]}
      />
      {value.restricted && (
        <>
          <div
            role="group"
            aria-label={t("access.roles")}
            className="flex flex-col gap-1"
          >
            <span className="text-xs font-semibold text-fg-subtle">
              {t("access.roles")}
            </span>
            {roles.data?.map((role) => (
              <label
                key={role.id}
                className="flex items-center gap-2 text-body-xs"
              >
                <input
                  type="checkbox"
                  checked={value.roleIds.includes(role.id)}
                  onChange={(e) =>
                    onChange({
                      ...value,
                      roleIds: toggle(value.roleIds, role.id, e.target.checked),
                    })
                  }
                />
                {role.name}
              </label>
            ))}
          </div>
          <div
            role="group"
            aria-label={t("access.teams")}
            className="flex flex-col gap-1"
          >
            <span className="text-xs font-semibold text-fg-subtle">
              {t("access.teams")}
            </span>
            {teams.data?.map((team) => (
              <label
                key={team.id}
                className="flex items-center gap-2 text-body-xs"
              >
                <input
                  type="checkbox"
                  checked={value.teamIds.includes(team.id)}
                  onChange={(e) =>
                    onChange({
                      ...value,
                      teamIds: toggle(value.teamIds, team.id, e.target.checked),
                    })
                  }
                />
                {team.name}
              </label>
            ))}
          </div>
          {blocked && (
            <p role="alert" className="text-xs text-red-600">
              {t("access.excludesSelf")}
            </p>
          )}
        </>
      )}
    </fieldset>
  );
}
