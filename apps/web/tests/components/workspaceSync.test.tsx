import { screen, waitFor } from "@testing-library/react";
import { useLocation } from "react-router";
import { act } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { NewWorkspaceDialog } from "../../src/components/NewWorkspaceDialog";
import { OfflineBanner } from "../../src/components/OfflineBanner";
import { Sidebar } from "../../src/components/SideBar";
import { SyncStatusBadge } from "../../src/components/SyncStatusBadge";
import { WorkspaceSwitcher } from "../../src/components/WorkspaceSwitcher";
import { useServerEvents } from "../../src/hooks/useServerEvents";
import { useSettingsDialog } from "../../src/hooks/useSettingsDialog";
import { useToasts } from "../../src/hooks/useToasts";
import { stubEventSource } from "../support/eventSource";
import { jsonBody, routeFetch } from "../support/fetch";
import { workspaceDto } from "../support/fixtures";
import { renderWithProviders } from "../support/render";

beforeEach(() => {
  vi.stubGlobal("matchMedia", (query: string) => ({
    matches: false,
    media: query,
    addEventListener: () => {},
    removeEventListener: () => {},
  }));
});

const serverInfo = (loggedIn: boolean) => ({
  configured: true,
  server_url: "https://yap.example",
  logged_in: loggedIn,
  email: "a@b.co",
  user_id: "u1",
  needs_resolve: false,
});

const personal = workspaceDto("owner", [], {
  id: "ws1",
  name: "Personal",
  kind: "personal",
});
const team = workspaceDto("admin", ["task.create"], {
  id: "ws2",
  name: "Team",
  kind: "team",
  role_name: "Admin",
});

function Where() {
  return <p data-testid="where">{useLocation().pathname}</p>;
}

const syncBody = (state: string, workspaces: unknown[] = []) => ({
  body: { state, workspaces },
});

describe("WorkspaceSwitcher", () => {
  it("lists the workspaces with roles and navigates", async () => {
    routeFetch({
      "GET /api/workspaces": { body: [personal, team] },
      "GET /api/server": { body: serverInfo(true) },
    });
    const { user } = renderWithProviders(
      <>
        <WorkspaceSwitcher />
        <Where />
      </>,
    );
    await user.click(
      await screen.findByRole("button", { name: "Switch workspace" }),
    );
    await user.click(
      await screen.findByRole("menuitem", { name: "Team · Admin" }),
    );
    expect(screen.getByTestId("where")).toHaveTextContent("/w/ws2/home");
  });

  it("creates a team workspace and opens it", async () => {
    const calls = routeFetch({
      "GET /api/workspaces": { body: [personal] },
      "GET /api/server": { body: serverInfo(true) },
      "POST /api/workspaces": {
        status: 201,
        body: { id: "ws9", name: "Crew", kind: "team" },
      },
    });
    const { user } = renderWithProviders(
      <>
        <WorkspaceSwitcher />
        <Where />
      </>,
    );
    await user.click(
      await screen.findByRole("button", { name: "Switch workspace" }),
    );
    await user.click(
      await screen.findByRole("menuitem", { name: "New team workspace" }),
    );
    await user.type(screen.getByLabelText("Name"), "Crew");
    await user.click(screen.getByRole("button", { name: "Create" }));
    await waitFor(() =>
      expect(screen.getByTestId("where")).toHaveTextContent("/w/ws9/home"),
    );
    const post = calls.find((c) => c.init?.method === "POST");
    expect(jsonBody(post!)).toEqual({ name: "Crew" });
  });

  it("opens Settings > Account for the new workspace item while logged out", async () => {
    routeFetch({
      "GET /api/workspaces": { body: [personal] },
      "GET /api/server": { body: serverInfo(false) },
    });
    function Section() {
      return <p data-testid="section">{useSettingsDialog() ?? "none"}</p>;
    }
    const { user } = renderWithProviders(
      <>
        <WorkspaceSwitcher />
        <Section />
      </>,
    );
    await user.click(
      await screen.findByRole("button", { name: "Switch workspace" }),
    );
    await user.click(
      await screen.findByRole("menuitem", { name: "New team workspace" }),
    );
    expect(screen.getByTestId("section")).toHaveTextContent("account");
  });

  it("keeps the dialog open and toasts when the workspace is read only", async () => {
    routeFetch({
      "POST /api/workspaces": {
        status: 503,
        body: { error: "offline_read_only" },
      },
    });
    function Toasts() {
      return (
        <p data-testid="toasts">
          {useToasts()
            .map((t) => t.body)
            .join("|")}
        </p>
      );
    }
    const { user } = renderWithProviders(
      <>
        <NewWorkspaceDialog open onClose={() => {}} />
        <Toasts />
      </>,
    );
    await user.type(screen.getByLabelText("Name"), "Crew");
    await user.click(screen.getByRole("button", { name: "Create" }));
    await waitFor(() =>
      expect(screen.getByTestId("toasts")).toHaveTextContent(
        "Offline – changes are not possible right now",
      ),
    );
    expect(screen.getByRole("dialog")).toBeVisible();
    expect(screen.getByLabelText("Name")).toHaveValue("Crew");
  });
});

describe("SyncStatusBadge", () => {
  it("is hidden when sync is off", async () => {
    routeFetch({ "GET /api/sync/status": syncBody("off") });
    const { container } = renderWithProviders(<SyncStatusBadge />);
    await waitFor(() => expect(fetch).toHaveBeenCalled());
    expect(container).toBeEmptyDOMElement();
  });

  it.each([
    ["ok", "Synced"],
    ["syncing", "Syncing"],
    ["offline", "Offline"],
    ["logged_out", "Logged out"],
  ])("shows %s as %s", async (state, label) => {
    routeFetch({ "GET /api/sync/status": syncBody(state) });
    renderWithProviders(<SyncStatusBadge />);
    expect(await screen.findByText(label)).toBeVisible();
  });

  it("lists rejected rows in a popover", async () => {
    routeFetch({
      "GET /api/workspaces": { body: [personal] },
      "GET /api/sync/status": syncBody("ok", [
        {
          workspace_id: "ws1",
          state: "rejected",
          pending: 0,
          rejected: [
            {
              table: "tasks",
              pk: {},
              reason: "foreign_key",
              at: "2026-01-01T10:00:00Z",
            },
          ],
        },
      ]),
    });
    const { user } = renderWithProviders(<SyncStatusBadge />);
    await user.click(
      await screen.findByRole("button", { name: /Rejected changes/ }),
    );
    expect(await screen.findByText("tasks")).toBeVisible();
    expect(screen.getByText(/foreign_key/)).toBeVisible();
    expect(await screen.findByText("Personal")).toBeVisible();
  });
});

describe("offline team workspace", () => {
  it("shows the banner and hides write controls", async () => {
    routeFetch({
      "GET /api/workspaces": {
        body: [workspaceDto("owner", [], { id: "ws1", kind: "team" })],
      },
      "GET /api/projects": { body: [] },
      "GET /api/w/ws1/projects": { body: [] },
      "GET /api/sync/status": syncBody("offline"),
      "GET /api/server": { body: serverInfo(true) },
    });
    renderWithProviders(
      <>
        <OfflineBanner />
        <Sidebar />
      </>,
    );
    expect(await screen.findByText("Offline – read only")).toBeVisible();
    expect(screen.queryByRole("button", { name: "New task" })).toBeNull();
  });

  it("keeps write controls while online", async () => {
    routeFetch({
      "GET /api/workspaces": {
        body: [workspaceDto("owner", [], { id: "ws1", kind: "team" })],
      },
      "GET /api/w/ws1/projects": { body: [] },
      "GET /api/sync/status": syncBody("ok"),
    });
    renderWithProviders(
      <>
        <OfflineBanner />
        <Sidebar />
      </>,
    );
    expect(
      await screen.findByRole("button", { name: "New task" }),
    ).toBeVisible();
    expect(screen.queryByText("Offline – read only")).toBeNull();
  });
});

describe("useServerEvents", () => {
  it("refreshes a workspace on a changed event and the status on a status event", async () => {
    const Fake = stubEventSource();
    function Harness() {
      useServerEvents();
      return null;
    }
    const { queryClient, unmount } = renderWithProviders(<Harness />);
    const spy = vi.spyOn(queryClient, "invalidateQueries");
    const source = Fake.instances[0];
    expect(source.url).toBe("/api/events");

    act(() => source.emit("changed", { ws: "ws2" }));
    expect(spy).toHaveBeenCalledWith({ queryKey: ["w", "ws2"] });
    expect(spy).toHaveBeenCalledWith({ queryKey: ["workspaces"] });

    act(() => source.emit("status", { state: "offline" }));
    expect(spy).toHaveBeenCalledWith({ queryKey: ["sync"] });

    unmount();
    expect(source.closed).toBe(true);
  });
});
