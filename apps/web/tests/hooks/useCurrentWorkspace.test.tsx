import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { useCurrentWorkspace } from "../../src/hooks/useCurrentWorkspace";
import { PERM } from "../../src/util/permissions";
import { routeFetch } from "../support/fetch";
import { workspaceDto } from "../support/fixtures";
import { renderWithProviders } from "../support/render";

function Probe() {
  const { can, kind } = useCurrentWorkspace();
  return (
    <p>
      {kind ?? "loading"} create:{String(can(PERM.projectManage))} delete:
      {String(can(PERM.projectDelete))}
    </p>
  );
}

describe("useCurrentWorkspace", () => {
  it("allows everything to an owner whatever the permission list says", async () => {
    routeFetch({
      "GET /api/workspaces": { body: [workspaceDto("owner", [])] },
    });
    renderWithProviders(<Probe />);
    expect(
      await screen.findByText("team create:true delete:true"),
    ).toBeInTheDocument();
  });

  it("allows only the listed permissions to other roles", async () => {
    routeFetch({
      "GET /api/workspaces": {
        body: [workspaceDto("member", [PERM.projectManage])],
      },
    });
    renderWithProviders(<Probe />);
    expect(
      await screen.findByText("team create:true delete:false"),
    ).toBeInTheDocument();
  });

  it("hides write controls of a viewer", async () => {
    routeFetch({
      "GET /api/workspaces": { body: [workspaceDto("viewer", [])] },
    });
    renderWithProviders(<Probe />);
    expect(
      await screen.findByText("team create:false delete:false"),
    ).toBeInTheDocument();
  });
});
