import { screen, waitFor } from "@testing-library/react";
import { useState } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import en from "../../src/i18n/en.json";
import { AccessEditor } from "../../src/components/AccessEditor";
import { CreateProjectForm } from "../../src/components/CreateProjectForm";
import { PlanList } from "../../src/components/PlanList";
import { SettingsModal } from "../../src/components/SettingsModal";
import { Sidebar } from "../../src/components/SideBar";
import { useAccessBlocked } from "../../src/hooks/useAccessBlocked";
import { openAccess, type AccessList } from "../../src/types/access";
import { jsonBody, routeFetch } from "../support/fetch";
import { MEMBER_DTOS, ROLE_DTOS, workspaceDto } from "../support/fixtures";
import { renderWithProviders } from "../support/render";

beforeEach(() => {
  vi.stubGlobal("matchMedia", (query: string) => ({
    matches: false,
    media: query,
    addEventListener: () => {},
    removeEventListener: () => {},
  }));
});

const TEAMS = [
  { id: "t1", name: "Core" },
  { id: "t2", name: "Other" },
];

// Routes for a team workspace where the user is membership m-me with the given role.
function teamRoutes(roleKey: string, permissions: string[], extra = {}) {
  return {
    "GET /api/workspaces": {
      body: [workspaceDto(roleKey, permissions, { role_id: `r-${roleKey}` })],
    },
    "GET /api/w/ws1/roles": { body: ROLE_DTOS },
    "GET /api/w/ws1/teams": { body: TEAMS },
    "GET /api/w/ws1/members": { body: MEMBER_DTOS },
    "GET /api/w/ws1/projects": { body: [] },
    ...extra,
  };
}

function Harness({ initial }: { initial: AccessList }) {
  const [value, setValue] = useState(initial);
  const blocked = useAccessBlocked(value);
  return (
    <>
      <AccessEditor value={value} onChange={setValue} />
      <button disabled={blocked}>save</button>
    </>
  );
}

const restricted = (
  roleIds: string[] = [],
  teamIds: string[] = [],
): AccessList => ({
  restricted: true,
  roleIds,
  teamIds,
});

describe("AccessEditor save rule", () => {
  // The user is in team t1 (MEMBER_DTOS[0]) with the "member" role.
  async function renderAs(
    roleKey: string,
    permissions: string[],
    initial: AccessList,
  ) {
    routeFetch(
      teamRoutes(roleKey, permissions, {
        "GET /api/workspaces": {
          body: [workspaceDto(roleKey, permissions, { role_id: "r-member" })],
        },
      }),
    );
    const view = renderWithProviders(<Harness initial={initial} />);
    await screen.findByRole("group", { name: en["access.roles"] });
    return view;
  }

  it("blocks a restricted list without the user's role or team", async () => {
    await renderAs("member", [], restricted(["r-viewer"], ["t2"]));
    await waitFor(() =>
      expect(screen.getByText(en["access.excludesSelf"])).toBeInTheDocument(),
    );
    expect(screen.getByRole("button", { name: "save" })).toBeDisabled();
  });

  it("allows it when the user's role is selected", async () => {
    await renderAs("member", [], restricted(["r-member"]));
    expect(screen.getByRole("button", { name: "save" })).toBeEnabled();
  });

  it("allows it when one of the user's teams is selected", async () => {
    await renderAs("member", [], restricted([], ["t1"]));
    expect(screen.getByRole("button", { name: "save" })).toBeEnabled();
  });

  it("allows it with access.bypass", async () => {
    await renderAs("member", ["access.bypass"], restricted(["r-viewer"]));
    expect(screen.getByRole("button", { name: "save" })).toBeEnabled();
  });

  it("allows it for an owner", async () => {
    await renderAs("owner", [], restricted(["r-viewer"]));
    expect(screen.getByRole("button", { name: "save" })).toBeEnabled();
  });

  it("never blocks an unrestricted list", async () => {
    routeFetch(teamRoutes("member", []));
    renderWithProviders(<Harness initial={openAccess} />);
    await screen.findByRole("button", { name: "save" });
    expect(screen.getByRole("button", { name: "save" })).toBeEnabled();
  });
});

describe("CreateProjectForm", () => {
  it("sends the access list in a team workspace", async () => {
    const calls = routeFetch(
      teamRoutes("owner", [], {
        "POST /api/w/ws1/projects": {
          status: 201,
          body: {
            id: "p1",
            name: "X",
            description: "",
            icon: "",
            identifier: "XX",
            task_count: 0,
          },
        },
      }),
    );
    const { user } = renderWithProviders(
      <CreateProjectForm onDone={() => {}} />,
    );
    await user.type(
      screen.getByLabelText(en["workspace.projects.create.name"]),
      "X",
    );
    await user.click(
      await screen.findByRole("radio", { name: en["access.restricted"] }),
    );
    await user.click(await screen.findByRole("checkbox", { name: "Member" }));
    await user.click(
      screen.getByRole("button", {
        name: en["workspace.projects.create.submit"],
      }),
    );
    await waitFor(() =>
      expect(calls.some((c) => c.init?.method === "POST")).toBe(true),
    );
    const post = calls.find((c) => c.init?.method === "POST")!;
    expect(jsonBody(post)).toMatchObject({
      name: "X",
      access: { restricted: true, role_ids: ["r-member"], team_ids: [] },
    });
  });

  it("sends no access in a personal workspace", async () => {
    const calls = routeFetch({
      "GET /api/workspaces": {
        body: [workspaceDto("owner", [], { kind: "personal" })],
      },
      "POST /api/w/ws1/projects": {
        status: 201,
        body: {
          id: "p1",
          name: "X",
          description: "",
          icon: "",
          identifier: "XX",
          task_count: 0,
        },
      },
    });
    const { user } = renderWithProviders(
      <CreateProjectForm onDone={() => {}} />,
    );
    await user.type(
      screen.getByLabelText(en["workspace.projects.create.name"]),
      "X",
    );
    await user.click(
      screen.getByRole("button", {
        name: en["workspace.projects.create.submit"],
      }),
    );
    await waitFor(() =>
      expect(calls.some((c) => c.init?.method === "POST")).toBe(true),
    );
    expect(
      jsonBody(calls.find((c) => c.init?.method === "POST")!),
    ).not.toHaveProperty("access");
  });
});

describe("write controls", () => {
  it("are hidden for a viewer and shown with the permission", async () => {
    routeFetch(teamRoutes("viewer", []));
    const { unmount } = renderWithProviders(
      <PlanList
        plans={[]}
        isLoading={false}
        isError={false}
        onRetry={() => {}}
        onCreate={() => {}}
      />,
    );
    await screen.findByText(en["project.plans.empty"]);
    await waitFor(() =>
      expect(
        screen.queryByRole("button", {
          name: new RegExp(en["project.plans.create.title"]),
        }),
      ).toBeNull(),
    );
    expect(
      screen.queryByRole("button", { name: /^\+ New$/ }),
    ).toBeNull();
    unmount();

    routeFetch(teamRoutes("member", ["plan.manage"]));
    renderWithProviders(
      <PlanList
        plans={[]}
        isLoading={false}
        isError={false}
        onRetry={() => {}}
        onCreate={() => {}}
      />,
    );
    expect(
      await screen.findByRole("button", { name: /^\+ New$/ }),
    ).toBeInTheDocument();
  });

  it("hide the sidebar's New task button for a viewer", async () => {
    routeFetch(teamRoutes("viewer", []));
    renderWithProviders(<Sidebar />);
    await screen.findByRole("navigation", { name: en["sidebar.nav.label"] });
    await waitFor(() =>
      expect(
        screen.queryByRole("button", { name: en["sidebar.newTask"] }),
      ).toBeNull(),
    );
  });
});

describe("team workspace", () => {
  it("hides Resources and the assistant in the sidebar", async () => {
    routeFetch(teamRoutes("owner", []));
    renderWithProviders(<Sidebar />);
    await waitFor(() =>
      expect(
        screen.queryByRole("link", { name: en["sidebar.resources"] }),
      ).toBeNull(),
    );
    expect(
      screen.queryByRole("link", { name: en["sidebar.assistant"] }),
    ).toBeNull();
    expect(
      screen.getByRole("link", { name: en["sidebar.home"] }),
    ).toBeInTheDocument();
  });

  it("keeps Resources and the assistant in a personal workspace", async () => {
    routeFetch({
      "GET /api/workspaces": {
        body: [workspaceDto("owner", [], { kind: "personal" })],
      },
      "GET /api/w/ws1/projects": { body: [] },
    });
    renderWithProviders(<Sidebar />);
    expect(
      await screen.findByRole("link", { name: en["sidebar.resources"] }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: en["sidebar.assistant"] }),
    ).toBeInTheDocument();
  });

  it("swaps GitHub and AI settings for members, roles and teams", async () => {
    routeFetch(teamRoutes("owner", []));
    renderWithProviders(<SettingsModal isOpen onClose={() => {}} />);
    expect(
      await screen.findByRole("button", { name: en["settings.members"] }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: en["settings.roles"] }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: en["settings.teams"] }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: en["settings.github"] }),
    ).toBeNull();
    expect(
      screen.queryByRole("button", { name: en["settings.ai"] }),
    ).toBeNull();
  });

  it("shows GitHub and AI but no team settings in a personal workspace", async () => {
    routeFetch({
      "GET /api/workspaces": {
        body: [workspaceDto("owner", [], { kind: "personal" })],
      },
    });
    renderWithProviders(<SettingsModal isOpen onClose={() => {}} />);
    expect(
      await screen.findByRole("button", { name: en["settings.github"] }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: en["settings.ai"] }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: en["settings.members"] }),
    ).toBeNull();
  });
});
