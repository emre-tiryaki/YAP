import { useState, type FormEvent } from "react";
import { FiMail } from "react-icons/fi";
import { useCurrentWorkspace } from "../hooks/useCurrentWorkspace";
import {
  useCreateInvitation,
  useInvitations,
  useRevokeInvitation,
} from "../hooks/useInvitations";
import { useDateFormat } from "../hooks/useDateFormat";
import { useRoles } from "../hooks/useRoles";
import { pushInfoToast } from "../hooks/useToasts";
import { useTranslate } from "../hooks/useTranslate";
import { adminErrorKey } from "../util/adminError";
import { serverErrorKey } from "../util/serverError";
import { AdminQueryState } from "./AdminQueryState";
import { Button } from "./Button";
import { EmptyState } from "./EmptyState";
import { FormError } from "./FormError";
import { SettingsGroup } from "./SettingsGroup";

export function SettingsInvitations() {
  const t = useTranslate();
  const date = useDateFormat();
  const invitations = useInvitations();
  const revoke = useRevokeInvitation();
  return (
    <div className="flex flex-col gap-6">
      <InviteForm />
      <AdminQueryState query={invitations}>
        {invitations.data?.length === 0 ? (
          <EmptyState compact icon={FiMail} title={t("invitations.empty")} />
        ) : (
          <SettingsGroup>
            {invitations.data?.map((invitation) => (
              <div
                key={invitation.id}
                className="flex items-center gap-4 px-5 py-3"
              >
                <div className="min-w-0 flex-1">
                  <p className="truncate text-sm font-medium text-fg">
                    {invitation.email}
                  </p>
                  <p className="text-caption text-fg-subtle">
                    {invitation.roleName} ·{" "}
                    {t("invitations.expires").replace(
                      "{date}",
                      date.date(invitation.expiresAt),
                    )}
                  </p>
                </div>
                <Button
                  variant="ghost"
                  aria-label={`${t("invitations.revoke")}: ${invitation.email}`}
                  loading={
                    revoke.isPending && revoke.variables === invitation.id
                  }
                  onClick={() => revoke.mutate(invitation.id)}
                >
                  {t("invitations.revoke")}
                </Button>
              </div>
            ))}
          </SettingsGroup>
        )}
      </AdminQueryState>
    </div>
  );
}

function InviteForm() {
  const t = useTranslate();
  const { isOwner } = useCurrentWorkspace();
  const roles = useRoles();
  const create = useCreateInvitation();
  const [email, setEmail] = useState("");
  const [roleId, setRoleId] = useState("");
  const [link, setLink] = useState<string | null>(null);
  // Only an owner may hand out the owner role.
  const options = (roles.data ?? []).filter(
    (r) => isOwner || r.systemKey !== "owner",
  );
  const chosen =
    roleId ||
    options.find((r) => r.systemKey === "member")?.id ||
    options[0]?.id ||
    "";

  function submit(event: FormEvent) {
    event.preventDefault();
    setLink(null);
    create.mutate(
      { email: email.trim(), roleId: chosen },
      {
        onSuccess: (result) => {
          setEmail("");
          setLink(result.link);
        },
      },
    );
  }

  async function copy() {
    if (!link) return;
    await navigator.clipboard.writeText(link);
    pushInfoToast(t("settings.invitations"), t("invitations.copied"));
  }

  return (
    <form onSubmit={submit} className="flex flex-col gap-3">
      <div className="flex items-end gap-3">
        <label className="flex min-w-0 flex-1 flex-col gap-1 text-body-xs text-fg-muted">
          {t("invitations.email")}
          <input
            type="email"
            required
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            className="rounded-md border border-line bg-layer-2 px-3 py-1.5 text-sm text-fg"
          />
        </label>
        <label className="flex flex-col gap-1 text-body-xs text-fg-muted">
          {t("invitations.role")}
          <select
            value={chosen}
            onChange={(e) => setRoleId(e.target.value)}
            className="rounded-md border border-line bg-layer-2 px-2 py-1.5 text-sm text-fg"
          >
            {options.map((role) => (
              <option key={role.id} value={role.id}>
                {role.name}
              </option>
            ))}
          </select>
        </label>
        <Button
          type="submit"
          variant="primary"
          size="lg"
          loading={create.isPending}
          disabled={chosen === ""}
        >
          {t("invitations.create")}
        </Button>
      </div>
      <FormError
        message={
          create.error
            ? t(serverErrorKey(create.error) ?? adminErrorKey(create.error))
            : null
        }
      />
      {link && (
        <div className="flex items-center gap-3 rounded-md border border-line bg-layer-2 px-3 py-2">
          <code className="min-w-0 flex-1 truncate text-caption">{link}</code>
          <Button onClick={() => void copy()}>
            {t("invitations.copyLink")}
          </Button>
        </div>
      )}
    </form>
  );
}
