import { screen, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { SettingsInvitations } from "../../src/components/SettingsInvitations";
import { jsonBody, routeFetch } from "../support/fetch";
import { ROLE_DTOS, workspaceDto } from "../support/fixtures";
import { renderWithProviders } from "../support/render";

const INVITATION = {
  id: "i1",
  email: "bob@example.com",
  role_id: "r-member",
  role_name: "Member",
  expires_at: "2026-06-01T00:00:00Z",
};

function routes(roleKey: string, extra = {}) {
  return {
    "GET /api/workspaces": { body: [workspaceDto(roleKey, ["member.invite"])] },
    "GET /api/w/ws1/roles": { body: ROLE_DTOS },
    "GET /api/w/ws1/invitations": { body: [INVITATION] },
    ...extra,
  };
}

describe("SettingsInvitations", () => {
  it("lists open invitations and revokes one", async () => {
    const calls = routeFetch(
      routes("owner", { "DELETE /api/w/ws1/invitations/i1": { status: 204 } }),
    );
    const { user } = renderWithProviders(<SettingsInvitations />);
    expect(await screen.findByText("bob@example.com")).toBeVisible();
    await user.click(
      screen.getByRole("button", { name: "Revoke: bob@example.com" }),
    );
    await waitFor(() =>
      expect(calls.some((c) => c.init?.method === "DELETE")).toBe(true),
    );
  });

  it("creates an invitation and offers the link to copy", async () => {
    const calls = routeFetch(
      routes("owner", {
        "POST /api/w/ws1/invitations": {
          status: 201,
          body: { id: "i2", link: "https://yap.example/invite/tok" },
        },
      }),
    );
    const { user } = renderWithProviders(<SettingsInvitations />);
    await user.type(await screen.findByLabelText("Email"), "eve@example.com");
    await user.selectOptions(screen.getByLabelText("Role"), "r-viewer");
    await user.click(screen.getByRole("button", { name: "Invite" }));
    expect(
      await screen.findByText("https://yap.example/invite/tok"),
    ).toBeVisible();
    const post = calls.find((c) => c.init?.method === "POST");
    expect(jsonBody(post!)).toEqual({
      email: "eve@example.com",
      role_id: "r-viewer",
    });
    await user.click(screen.getByRole("button", { name: "Copy link" }));
    expect(await navigator.clipboard.readText()).toBe("https://yap.example/invite/tok");
  });

  it("offers the owner role to owners only", async () => {
    routeFetch(routes("admin"));
    renderWithProviders(<SettingsInvitations />);
    await screen.findByText("bob@example.com");
    await waitFor(() =>
      expect(screen.getByLabelText("Role")).toHaveTextContent("Member"),
    );
    expect(screen.getByLabelText("Role")).not.toHaveTextContent("Owner");
  });
});
