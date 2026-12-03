import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import {
  FiCheck,
  FiChevronDown,
  FiPlus,
  FiUser,
  FiUsers,
} from "react-icons/fi";
import { useNavigate } from "react-router";
import { listWorkspaces } from "../api/client";
import { useServerAccount } from "../hooks/useServerAccount";
import { openSettings } from "../hooks/useSettingsDialog";
import { useTranslate } from "../hooks/useTranslate";
import { useWorkspaceId } from "../hooks/useWorkspaceId";
import { Menu } from "./Menu";
import { MenuItem } from "./MenuItem";
import { MenuSeparator } from "./MenuSeparator";
import { NewWorkspaceDialog } from "./NewWorkspaceDialog";

export function WorkspaceSwitcher() {
  const t = useTranslate();
  const ws = useWorkspaceId();
  const navigate = useNavigate();
  const list = useQuery({ queryKey: ["workspaces"], queryFn: listWorkspaces });
  const server = useServerAccount();
  const [isNewOpen, setIsNewOpen] = useState(false);
  const workspaces = list.data ?? [];
  const current = workspaces.find((w) => w.id === ws);
  const KindIcon = current?.kind === "team" ? FiUsers : FiUser;

  return (
    <>
      <Menu
        trigger={({ ref, ...props }) => (
          <button
            ref={ref}
            type="button"
            aria-label={t("workspace.switcher.label")}
            {...props}
            className="flex min-w-0 cursor-pointer items-center gap-1.5 rounded-md px-1.5 py-1 text-body-xs font-semibold text-fg hover:bg-layer-1-hover"
          >
            <KindIcon aria-hidden className="shrink-0 text-fg-subtle" />
            <span className="truncate">{current?.name ?? t("app.name")}</span>
            <FiChevronDown
              aria-hidden
              className="shrink-0 text-fg-placeholder"
            />
          </button>
        )}
      >
        {workspaces.map((w) => (
          <MenuItem
            key={w.id}
            icon={
              w.id === ws ? (
                <FiCheck aria-hidden />
              ) : w.kind === "team" ? (
                <FiUsers aria-hidden />
              ) : (
                <FiUser aria-hidden />
              )
            }
            label={`${w.name} · ${w.roleName}`}
            onSelect={() => navigate(`/w/${w.id}/home`)}
          />
        ))}
        {server.data?.configured && (
          <>
            <MenuSeparator />
            <MenuItem
              icon={<FiPlus aria-hidden />}
              label={t("workspace.switcher.new")}
              onSelect={() =>
                server.data.loggedIn
                  ? setIsNewOpen(true)
                  : openSettings("account")
              }
            />
          </>
        )}
      </Menu>
      <NewWorkspaceDialog
        open={isNewOpen}
        onClose={() => setIsNewOpen(false)}
      />
    </>
  );
}
