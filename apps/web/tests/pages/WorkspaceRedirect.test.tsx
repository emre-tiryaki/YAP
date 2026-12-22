import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";
import { MemoryRouter, Route, Routes, useLocation } from "react-router";
import WorkspaceRedirect from "../../src/pages/WorkspaceRedirect";
import { LAST_WORKSPACE_KEY } from "../../src/util/lastWorkspace";
import { mockFetch } from "../support/fetch";

const list = [
  { id: "team1", name: "Team", kind: "team", membership_id: "m2" },
  { id: "pers1", name: "Personal", kind: "personal", membership_id: "m1" },
];

function Where() {
  const { pathname, search } = useLocation();
  return <p data-testid="where">{pathname + search}</p>;
}

function renderAt(path: string) {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={[path]}>
        <Routes>
          <Route path="/" element={<WorkspaceRedirect />} />
          <Route path="/projects/*" element={<WorkspaceRedirect />} />
          <Route path="/w/*" element={<Where />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

describe("WorkspaceRedirect", () => {
  beforeEach(() => localStorage.clear());

  it("sends / to the personal workspace home", async () => {
    mockFetch({ body: list });
    renderAt("/");
    expect(await screen.findByTestId("where")).toHaveTextContent(
      "/w/pers1/home",
    );
  });

  it("prefers the stored workspace when it is in the list", async () => {
    localStorage.setItem(LAST_WORKSPACE_KEY, "team1");
    mockFetch({ body: list });
    renderAt("/");
    expect(await screen.findByTestId("where")).toHaveTextContent(
      "/w/team1/home",
    );
  });

  it("ignores a stored workspace that is gone and keeps the old path", async () => {
    localStorage.setItem(LAST_WORKSPACE_KEY, "deleted");
    mockFetch({ body: list });
    renderAt("/projects/p1?x=1");
    expect(await screen.findByTestId("where")).toHaveTextContent(
      "/w/pers1/projects/p1?x=1",
    );
  });
});
