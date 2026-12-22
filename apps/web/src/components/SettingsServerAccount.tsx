import { useState, type FormEvent } from "react";
import { useDateFormat } from "../hooks/useDateFormat";
import {
  useDevices,
  useLogin,
  useLogout,
  useRegister,
  useRevokeDevice,
  useServerAccount,
} from "../hooks/useServerAccount";
import { useTranslate } from "../hooks/useTranslate";
import { serverErrorKey } from "../util/serverError";
import { Button } from "./Button";
import { FormError } from "./FormError";
import { LoginResolveDialog } from "./LoginResolveDialog";
import { SettingsGroup } from "./SettingsGroup";
import { TextInput } from "./TextInput";

const MIN_PASSWORD = 10;

// Account on the sync server. Nothing shows while no server is configured.
export function SettingsServerAccount() {
  const info = useServerAccount();
  if (!info.data?.configured) return null;
  return (
    <>
      {info.data.loggedIn ? (
        <LoggedIn email={info.data.email} />
      ) : (
        <LoginForm />
      )}
      <LoginResolveDialog />
    </>
  );
}

function LoginForm() {
  const t = useTranslate();
  const login = useLogin();
  const register = useRegister();
  const [isRegister, setIsRegister] = useState(false);
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [displayName, setDisplayName] = useState("");
  const [invalid, setInvalid] = useState(false);
  const mutation = isRegister ? register : login;

  function submit(event: FormEvent) {
    event.preventDefault();
    if (
      isRegister &&
      (password.length < MIN_PASSWORD || displayName.trim() === "")
    ) {
      setInvalid(true);
      return;
    }
    setInvalid(false);
    if (isRegister)
      register.mutate({ email, password, displayName: displayName.trim() });
    else login.mutate({ email, password });
  }

  const error = invalid
    ? t(
        password.length < MIN_PASSWORD
          ? "server.account.passwordShort"
          : "settings.account.nameRequired",
      )
    : mutation.error
      ? t(serverErrorKey(mutation.error) ?? "common.error")
      : null;

  return (
    <SettingsGroup title={t("server.account.title")}>
      <form onSubmit={submit} className="flex flex-col gap-3 px-5 py-4">
        <TextInput
          label={t("server.account.email")}
          type="email"
          required
          value={email}
          onChange={(e) => setEmail(e.target.value)}
        />
        <TextInput
          label={t("server.account.password")}
          type="password"
          required
          value={password}
          onChange={(e) => setPassword(e.target.value)}
        />
        {isRegister && (
          <TextInput
            label={t("server.account.displayName")}
            required
            value={displayName}
            onChange={(e) => setDisplayName(e.target.value)}
          />
        )}
        <FormError message={error} />
        <div className="flex items-center gap-3">
          <Button type="submit" variant="primary" loading={mutation.isPending}>
            {t(isRegister ? "server.account.register" : "server.account.login")}
          </Button>
          <Button
            variant="ghost"
            onClick={() => {
              setIsRegister(!isRegister);
              setInvalid(false);
            }}
          >
            {t(
              isRegister
                ? "server.account.toLogin"
                : "server.account.toRegister",
            )}
          </Button>
        </div>
      </form>
    </SettingsGroup>
  );
}

function LoggedIn({ email }: { email: string }) {
  const t = useTranslate();
  const logout = useLogout();
  const devices = useDevices(true);
  const revoke = useRevokeDevice();
  const date = useDateFormat();

  return (
    <div className="flex flex-col gap-6">
      <SettingsGroup title={t("server.account.title")}>
        <div className="flex items-center justify-between gap-4 px-5 py-4">
          <p className="min-w-0 truncate text-sm text-fg">
            {t("server.account.signedInAs")} <strong>{email}</strong>
          </p>
          <Button loading={logout.isPending} onClick={() => logout.mutate()}>
            {t("server.account.logout")}
          </Button>
        </div>
      </SettingsGroup>
      <SettingsGroup title={t("server.devices.title")}>
        {devices.data?.map((device) => (
          <div key={device.id} className="flex items-center gap-4 px-5 py-3">
            <div className="min-w-0 flex-1">
              <p className="truncate text-sm font-medium text-fg">
                {device.name}
                {device.current && (
                  <span className="ml-2 text-xs font-normal text-fg-subtle">
                    ({t("server.devices.thisDevice")})
                  </span>
                )}
              </p>
              <p className="text-caption text-fg-subtle">
                {t("server.devices.lastUsed")}{" "}
                {device.lastUsedAt
                  ? date.dateTime(device.lastUsedAt)
                  : t("server.devices.never")}
              </p>
            </div>
            {!device.current && (
              <Button
                variant="ghost"
                aria-label={`${t("server.devices.revoke")}: ${device.name}`}
                loading={revoke.isPending && revoke.variables === device.id}
                onClick={() => revoke.mutate(device.id)}
              >
                {t("server.devices.revoke")}
              </Button>
            )}
          </div>
        ))}
        {devices.isError && (
          <p role="alert" className="px-5 py-3 text-body-xs text-danger">
            {t(serverErrorKey(devices.error) ?? "common.error")}
          </p>
        )}
      </SettingsGroup>
    </div>
  );
}
