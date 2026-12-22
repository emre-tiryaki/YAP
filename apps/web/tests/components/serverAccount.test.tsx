import { screen, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { SettingsServerAccount } from "../../src/components/SettingsServerAccount";
import { jsonBody, routeFetch } from "../support/fetch";
import { renderWithProviders } from "../support/render";

const loggedOut = {
  configured: true,
  server_url: "https://yap.example",
  logged_in: false,
  email: "",
  user_id: "",
  needs_resolve: false,
};

describe("SettingsServerAccount", () => {
  it("shows nothing while no server is configured", async () => {
    routeFetch({
      "GET /api/server": { body: { ...loggedOut, configured: false } },
    });
    const { container } = renderWithProviders(<SettingsServerAccount />);
    await waitFor(() => expect(fetch).toHaveBeenCalled());
    expect(container).toBeEmptyDOMElement();
  });

  it("logs in, asks how to merge and sends the choice", async () => {
    let pending = false;
    const calls = routeFetch({
      "GET /api/server": () => ({
        body: { ...loggedOut, logged_in: pending, needs_resolve: pending },
      }),
      "POST /api/server/login": () => {
        pending = true;
        return { body: { needs_resolve: true } };
      },
      "POST /api/server/login/resolve": () => {
        pending = false;
        return { body: { ok: true } };
      },
      "GET /api/server/devices": { body: [] },
    });
    const { user } = renderWithProviders(<SettingsServerAccount />);
    await user.type(await screen.findByLabelText("Email"), "a@b.co");
    await user.type(screen.getByLabelText("Password"), "secret-password");
    await user.click(screen.getByRole("button", { name: "Log in" }));

    await user.click(
      await screen.findByRole("button", { name: "Merge into my account" }),
    );
    const resolve = calls.find((c) => c.url === "/api/server/login/resolve");
    expect(jsonBody(resolve!)).toEqual({ mode: "merge" });
    expect(await screen.findByText("Your account is connected.")).toBeVisible();
  });

  it("shows the backup path when the merge fails", async () => {
    routeFetch({
      "GET /api/server": {
        body: { ...loggedOut, logged_in: true, needs_resolve: true },
      },
      "POST /api/server/login/resolve": {
        status: 500,
        body: { error: "merge_failed", backup_path: "/tmp/backup.zip" },
      },
      "GET /api/server/devices": { body: [] },
    });
    const { user } = renderWithProviders(<SettingsServerAccount />);
    await user.click(
      await screen.findByRole("button", { name: "Merge into my account" }),
    );
    expect(await screen.findByText("/tmp/backup.zip")).toBeVisible();
    expect(screen.getByRole("alert")).toHaveTextContent("The merge failed");
  });

  it("replace shows the returned backup path", async () => {
    routeFetch({
      "GET /api/server": {
        body: { ...loggedOut, logged_in: true, needs_resolve: true },
      },
      "POST /api/server/login/resolve": {
        body: { ok: true, backup_path: "/tmp/old.zip" },
      },
      "GET /api/server/devices": { body: [] },
    });
    const { user } = renderWithProviders(<SettingsServerAccount />);
    await user.click(
      await screen.findByRole("button", { name: "Back up and replace" }),
    );
    expect(await screen.findByText("/tmp/old.zip")).toBeVisible();
  });

  it("validates a new account and maps server errors", async () => {
    const calls = routeFetch({
      "GET /api/server": { body: loggedOut },
      "POST /api/server/register": {
        status: 409,
        body: { error: "email_taken" },
      },
    });
    const { user } = renderWithProviders(<SettingsServerAccount />);
    await user.click(
      await screen.findByRole("button", { name: "Create account" }),
    );
    await user.type(screen.getByLabelText("Email"), "a@b.co");
    await user.type(screen.getByLabelText("Password"), "short");
    await user.type(screen.getByLabelText("Display name"), "Ann");
    await user.click(screen.getByRole("button", { name: "Create account" }));
    expect(screen.getByRole("alert")).toHaveTextContent(
      "at least 10 characters",
    );
    expect(calls.some((c) => c.url === "/api/server/register")).toBe(false);

    await user.type(screen.getByLabelText("Password"), "-long-enough");
    await user.click(screen.getByRole("button", { name: "Create account" }));
    expect(
      await screen.findByText("This email already has an account."),
    ).toBeVisible();
    const register = calls.find((c) => c.url === "/api/server/register");
    expect(jsonBody(register!)).toEqual({
      email: "a@b.co",
      password: "short-long-enough",
      display_name: "Ann",
    });
  });

  it("lists devices and revokes another one", async () => {
    const calls = routeFetch({
      "GET /api/server": {
        body: { ...loggedOut, logged_in: true, email: "a@b.co" },
      },
      "GET /api/server/devices": {
        body: [
          {
            id: "d1",
            device_name: "Laptop",
            created_at: "2026-01-01T00:00:00Z",
            last_used_at: "2026-02-01T00:00:00Z",
            current: true,
          },
          {
            id: "d2",
            device_name: "Phone",
            created_at: "2026-01-01T00:00:00Z",
            last_used_at: null,
            current: false,
          },
        ],
      },
      "DELETE /api/server/devices/d2": { status: 204 },
    });
    const { user } = renderWithProviders(<SettingsServerAccount />);
    expect(await screen.findByText("(this device)")).toBeVisible();
    expect(screen.getAllByRole("button", { name: /Revoke/ })).toHaveLength(1);
    await user.click(screen.getByRole("button", { name: "Revoke: Phone" }));
    await waitFor(() =>
      expect(
        calls.some((c) => c.init?.method === "DELETE" && c.url.endsWith("/d2")),
      ).toBe(true),
    );
  });
});
