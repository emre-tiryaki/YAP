import { screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import en from "../../src/i18n/en.json";
import { makeStatus } from "../support/fixtures";
import { jsonBody, mockFetch } from "../support/fetch";
import { renderWithProviders } from "../support/render";
import { CommentComposer } from "../../src/components/CommentComposer";
import { CreateProjectForm } from "../../src/components/CreateProjectForm";
import { QuickAddTask } from "../../src/components/QuickAddTask";

const taskDto = {
    id: "t1", title: "New", description: "", project_id: "p1", project_name: "P", plan_id: "pl1",
    status_id: "s1", position: "a0", due_date: null, start_date: null, blocked: false, priority: "none",
    number: 1, status_category: "todo", completed_at: null,
    created_at: "2026-01-01T00:00:00Z", updated_at: "2026-01-01T00:00:00Z",
};

describe("CommentComposer", () => {
    const placeholder = en["task.detail.commentPlaceholder"];
    const submit = () => screen.getByRole("button", { name: en["task.detail.commentSubmit"] });

    it("cannot submit an empty or blank comment", async () => {
        const { user } = renderWithProviders(<CommentComposer taskId="t1" />);
        expect(submit()).toBeDisabled();
        await user.type(screen.getByLabelText(placeholder), "   ");
        expect(submit()).toBeDisabled();
    });

    it("posts the trimmed body and clears the box", async () => {
        const calls = mockFetch({ body: { id: "c", task_id: "t1", author_id: "u", author_name: "A", body: "hi", created_at: "2026-01-01T00:00:00Z", updated_at: "2026-01-01T00:00:00Z", is_own: true } });
        const { user } = renderWithProviders(<CommentComposer taskId="t1" />);
        const box = screen.getByLabelText(placeholder);
        await user.type(box, "  hi there ");
        await user.click(submit());
        await waitFor(() => expect(box).toHaveValue(""));
        expect(calls[0].url).toBe("/api/w/ws1/tasks/t1/comments");
        expect(jsonBody(calls[0])).toEqual({ body: "hi there" });
    });

    it("sends with Ctrl+Enter", async () => {
        const calls = mockFetch({ body: { id: "c", task_id: "t1", author_id: "u", author_name: "A", body: "x", created_at: "2026-01-01T00:00:00Z", updated_at: "2026-01-01T00:00:00Z", is_own: true } });
        const { user } = renderWithProviders(<CommentComposer taskId="t1" />);
        await user.type(screen.getByLabelText(placeholder), "x{Control>}{Enter}{/Control}");
        await waitFor(() => expect(calls.length).toBeGreaterThan(0));
        expect(jsonBody(calls[0])).toEqual({ body: "x" });
    });

    it("keeps the draft and shows an error when saving fails", async () => {
        mockFetch({ status: 500, body: { error: "internal" } });
        const { user } = renderWithProviders(<CommentComposer taskId="t1" />);
        const box = screen.getByLabelText(placeholder);
        await user.type(box, "keep me");
        await user.click(submit());
        expect(await screen.findByRole("alert")).toHaveTextContent(en["task.detail.commentError"]);
        expect(box).toHaveValue("keep me");
    });
});

describe("QuickAddTask", () => {
    const status = makeStatus({ id: "s1", category: "in_progress" });
    const name = en["plan.task.create.name"];

    function setup(isOpen: boolean) {
        const onOpenChange = vi.fn();
        const view = renderWithProviders(
            <QuickAddTask projectId="p1" planId="pl1" status={status} variant="list" isOpen={isOpen} onOpenChange={onOpenChange} />,
        );
        return { onOpenChange, ...view };
    }

    it("shows an add button that opens the field", async () => {
        const { user, onOpenChange } = setup(false);
        await user.click(screen.getByRole("button", { name: en["plan.quickAdd.add"] }));
        expect(onOpenChange).toHaveBeenCalledWith(true);
    });

    it("adds a task on Enter into the status and keeps the field for the next one", async () => {
        const calls = mockFetch({ body: taskDto });
        const { user } = setup(true);
        const input = screen.getByLabelText(name);
        await user.type(input, "  Write tests {Enter}");
        expect(input).toHaveValue("");
        expect(input).toHaveFocus();
        await waitFor(() => expect(calls[0]).toBeDefined());
        expect(calls[0].url).toBe("/api/w/ws1/projects/p1/tasks");
        expect(jsonBody(calls[0])).toMatchObject({ title: "Write tests", plan_id: "pl1", status_id: "s1" });
    });

    it("ignores a blank title", async () => {
        const calls = mockFetch({ body: taskDto });
        const { user } = setup(true);
        await user.type(screen.getByLabelText(name), "   {Enter}");
        expect(calls).toHaveLength(0);
    });

    it("closes on Escape and when left empty, not while typing", async () => {
        const { user, onOpenChange } = setup(true);
        const input = screen.getByLabelText(name);
        await user.type(input, "abc{Escape}");
        expect(onOpenChange).toHaveBeenCalledWith(false);
        expect(input).toHaveValue("");
        onOpenChange.mockClear();
        await user.type(input, "draft");
        await user.tab();
        expect(onOpenChange).not.toHaveBeenCalled();
    });
});

describe("CreateProjectForm", () => {
    const projectDto = { id: "p9", name: "Alpha", description: "", icon: "", identifier: "ALP", task_count: 0, done_task_count: 0 };

    it("creates the project and reports done", async () => {
        const calls = mockFetch({ body: projectDto });
        const onDone = vi.fn();
        const { user } = renderWithProviders(<CreateProjectForm onDone={onDone} />);
        await user.type(screen.getByLabelText(en["workspace.projects.create.name"]), "Alpha");
        await user.click(screen.getByRole("button", { name: en["workspace.projects.create.submit"] }));
        await waitFor(() => expect(onDone).toHaveBeenCalledOnce());
        const post = calls.find((c) => c.init?.method === "POST")!;
        expect(post.url).toBe("/api/w/ws1/projects");
        expect(jsonBody(post)).toMatchObject({ name: "Alpha", description: "", icon: "" });
    });

    it("explains an invalid_input error", async () => {
        mockFetch({ status: 400, body: { error: "invalid_input" } });
        const onDone = vi.fn();
        const { user } = renderWithProviders(<CreateProjectForm onDone={onDone} />);
        await user.type(screen.getByLabelText(en["workspace.projects.create.name"]), "x");
        await user.click(screen.getByRole("button", { name: en["workspace.projects.create.submit"] }));
        expect(await screen.findByText(en["project.invalid"])).toBeInTheDocument();
        expect(onDone).not.toHaveBeenCalled();
    });

    it("shows the generic error for other failures", async () => {
        mockFetch({ status: 500, body: { error: "internal" } });
        const { user } = renderWithProviders(<CreateProjectForm onDone={() => {}} />);
        await user.type(screen.getByLabelText(en["workspace.projects.create.name"]), "x");
        await user.click(screen.getByRole("button", { name: en["workspace.projects.create.submit"] }));
        expect(await screen.findByText(en["common.error"])).toBeInTheDocument();
    });
});
