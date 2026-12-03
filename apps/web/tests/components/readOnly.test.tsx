import { DndContext } from "@dnd-kit/core";
import { screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import en from "../../src/i18n/en.json";
import { CommentItem } from "../../src/components/CommentItem";
import { KanbanColumn } from "../../src/components/KanbanColumn";
import { TaskBody } from "../../src/components/TaskBody";
import { routeFetch } from "../support/fetch";
import { makeStatus, makeTask, workspaceDto } from "../support/fixtures";
import { renderWithProviders } from "../support/render";

beforeEach(() => {
  vi.stubGlobal("ResizeObserver", class { observe() {} unobserve() {} disconnect() {} });
  vi.stubGlobal("matchMedia", () => ({
    matches: false,
    addEventListener: () => {},
    removeEventListener: () => {},
  }));
});

function routes(roleKey: string, permissions: string[]) {
  return {
    "GET /api/workspaces": { body: [workspaceDto(roleKey, permissions)] },
  };
}

const status = makeStatus({ id: "s1", title: "Todo" });
const group = {
  id: "s1",
  label: "Todo",
  color: "#999",
  status,
  tasks: [makeTask()],
} as never;

function column() {
  return (
    <DndContext>
      <KanbanColumn
        group={group}
        plain={false}
        statuses={[status]}
        projectId="p1"
        planId="pl1"
        hiddenCount={0}
        collapsed={false}
        visible={new Set()}
        onToggleCollapsed={() => {}}
        onEdit={() => {}}
        onTaskAction={() => {}}
        onOpenTask={() => {}}
      />
    </DndContext>
  );
}

describe("read-only without permission", () => {
  it("hides the status handle, edit and add buttons for a viewer", async () => {
    routeFetch(routes("viewer", []));
    renderWithProviders(column());
    await screen.findByText("Todo");
    await waitFor(() =>
      expect(
        screen.queryByLabelText(new RegExp(en["plan.status.edit.title"])),
      ).toBeNull(),
    );
    expect(
      screen.queryByLabelText(new RegExp(en["plan.status.reorder"])),
    ).toBeNull();
    expect(screen.queryByLabelText(new RegExp(en["plan.task.add"]))).toBeNull();
  });

  it("shows them with the permissions", async () => {
    routeFetch(routes("member", ["plan.manage", "task.create", "task.edit"]));
    renderWithProviders(column());
    expect(
      await screen.findByLabelText(new RegExp(en["plan.status.edit.title"])),
    ).toBeInTheDocument();
    expect(
      screen.getByLabelText(new RegExp(en["plan.status.reorder"])),
    ).toBeInTheDocument();
  });

  it("makes the task title read-only for a viewer", async () => {
    routeFetch(routes("viewer", []));
    renderWithProviders(
      <TaskBody
        projectId="p1"
        planId="pl1"
        task={makeTask()}
        statuses={[status]}
        full={false}
      />,
    );
    await waitFor(() =>
      expect(screen.getByLabelText(en["form.title"])).toHaveAttribute(
        "readonly",
      ),
    );
  });

  it("keeps the title editable with task.edit", async () => {
    routeFetch(routes("member", ["task.edit"]));
    renderWithProviders(
      <TaskBody
        projectId="p1"
        planId="pl1"
        task={makeTask()}
        statuses={[status]}
        full={false}
      />,
    );
    await waitFor(() =>
      expect(screen.getByLabelText(en["form.title"])).not.toHaveAttribute(
        "readonly",
      ),
    );
  });

  it("hides edit and delete on an own comment without comment.create", async () => {
    routeFetch(routes("viewer", []));
    const comment = {
      id: "c1",
      taskId: "t1",
      authorId: "u1",
      authorName: "Me",
      body: "hi",
      createdAt: new Date(),
      updatedAt: new Date(),
      isOwn: true,
    };
    renderWithProviders(<CommentItem taskId="t1" comment={comment} />);
    await screen.findByText("hi");
    await waitFor(() =>
      expect(screen.queryByLabelText(en["task.detail.editComment"])).toBeNull(),
    );
  });
});
