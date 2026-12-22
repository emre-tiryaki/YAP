import { screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import en from "../../src/i18n/en.json";
import { SettingsMembers } from "../../src/components/SettingsMembers";
import { SettingsRoles } from "../../src/components/SettingsRoles";
import { useToasts } from "../../src/hooks/useToasts";
import { jsonBody, routeFetch } from "../support/fetch";
import { MEMBER_DTOS, ROLE_DTOS, workspaceDto } from "../support/fixtures";
import { renderWithProviders } from "../support/render";

function Toasts() {
  return (
    <>
      {useToasts().map((toast) => (
        <p key={toast.id}>{toast.body}</p>
      ))}
    </>
  );
}


const owner = [workspaceDto("owner", [])];

describe("SettingsRoles", () => {
  it("creates a role and sends the toggled permissions", async () => {
    const calls = routeFetch({
      "GET /api/workspaces": { body: owner },
      "GET /api/w/ws1/roles": { body: ROLE_DTOS },
      "POST /api/w/ws1/roles": { status: 201, body: ROLE_DTOS[2] },
      "PATCH /api/w/ws1/roles/r-viewer": { body: ROLE_DTOS[2] },
    });
    const { user } = renderWithProviders(<SettingsRoles />);

    await user.type(
      await screen.findByRole("textbox", { name: en["roles.name"] }),
      "Reviewer",
    );
    await user.click(screen.getByRole("button", { name: en["roles.create"] }));
    const post = calls.find((c) => c.init?.method === "POST");
    expect(jsonBody(post!)).toEqual({ name: "Reviewer", permissions: [] });

    const viewer = await screen.findByRole("group", {
      name: "Permissions of Viewer",
    });
    await user.click(
      viewer.querySelector<HTMLInputElement>('input[type="checkbox"]')!,
    );
    const patch = calls.find((c) => c.init?.method === "PATCH");
    expect(jsonBody(patch!)).toEqual({ permissions: ["project.manage"] });
  });

  it("keeps the owner role read-only", async () => {
    routeFetch({
      "GET /api/workspaces": { body: owner },
      "GET /api/w/ws1/roles": { body: ROLE_DTOS },
    });
    renderWithProviders(<SettingsRoles />);
    const group = await screen.findByRole("group", {
      name: "Permissions of Owner",
    });
    const boxes = group.querySelectorAll<HTMLInputElement>(
      'input[type="checkbox"]',
    );
    expect([...boxes].every((box) => box.disabled && box.checked)).toBe(true);
  });

  it("shows a message without the permission", async () => {
    routeFetch({
      "GET /api/workspaces": { body: owner },
      "GET /api/w/ws1/roles": { status: 403, body: { error: "forbidden" } },
    });
    renderWithProviders(<SettingsRoles />);
    expect(await screen.findByText(en["admin.forbidden"])).toBeInTheDocument();
  });
});

describe("SettingsMembers", () => {
  it("changes a role and toasts last_owner on failure", async () => {
    const calls = routeFetch({
      "GET /api/workspaces": { body: owner },
      "GET /api/w/ws1/roles": { body: ROLE_DTOS },
      "GET /api/w/ws1/members": { body: MEMBER_DTOS },
      "PATCH /api/w/ws1/members/m-bob": {
        body: { ...MEMBER_DTOS[1], role_id: "r-viewer" },
      },
      "PATCH /api/w/ws1/members/m-me": {
        status: 409,
        body: { error: "last_owner" },
      },
    });
    const { user } = renderWithProviders(
      <>
        <SettingsMembers />
        <Toasts />
      </>,
    );

    const bob = await screen.findByRole("combobox", { name: "Role of Bob" });
    await user.selectOptions(bob, "r-viewer");
    const patch = calls.find((c) => c.url.endsWith("/m-bob"));
    expect(jsonBody(patch!)).toEqual({ role_id: "r-viewer" });

    await user.selectOptions(
      screen.getByRole("combobox", { name: "Role of Me" }),
      "r-viewer",
    );
    await waitFor(() =>
      expect(screen.getByText(en["admin.error.lastOwner"])).toBeInTheDocument(),
    );
  });

  it("lets only an owner pick the owner role", async () => {
    routeFetch({
      "GET /api/workspaces": {
        body: [workspaceDto("admin", ["member.manage"])],
      },
      "GET /api/w/ws1/roles": { body: ROLE_DTOS },
      "GET /api/w/ws1/members": { body: MEMBER_DTOS },
    });
    renderWithProviders(<SettingsMembers />);
    const bob = await screen.findByRole("combobox", { name: "Role of Bob" });
    await waitFor(() =>
      expect(within(bob).getByRole("option", { name: "Owner" })).toBeDisabled(),
    );
    expect(bob).toBeEnabled();
  });
});
