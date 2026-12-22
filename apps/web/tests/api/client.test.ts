import { afterEach, describe, expect, it, vi } from "vitest";
import { jsonBody, mockFetch } from "../support/fetch";
import {
    ApiError,
    addRepository,
    createAiChat,
    createAiConnection,
    createTask,
    getAiStatus,
    getWorkspace,
    importAccount,
    listPlanTasks,
    listProjects,
    listRecentComments,
    listRepoCommits,
    listResources,
    listTaskActivity,
    listUpcomingTasks,
    moveTask,
    readResourceText,
    repoContentUrl,
    resourceContentUrl,
    resetAccount,
    saveResourceText,
    search,
    updateAiConnection,
    updateTask,
    updateUserSettings,
    uploadFile,
} from "../../src/api/client";

afterEach(() => vi.unstubAllGlobals());

const taskDto = {
    id: "t1",
    title: "Task",
    description: "d",
    project_id: "p1",
    project_name: "Proj",
    plan_id: "pl1",
    status_id: "s1",
    position: "a0",
    due_date: "2026-06-15T00:00:00Z",
    start_date: null,
    blocked: false,
    priority: "high",
    number: 3,
    status_category: "todo",
    completed_at: null,
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-02T00:00:00Z",
};

describe("errors", () => {
    it("throws ApiError with the status and the backend's error code", async () => {
        mockFetch({ status: 409, body: { error: "stale" } });
        const error = await listProjects("ws1").catch((e: unknown) => e);
        expect(error).toBeInstanceOf(ApiError);
        expect(error).toMatchObject({ status: 409, message: "stale" });
    });

    it("uses 'unknown' when the body is not the expected JSON", async () => {
        mockFetch({ status: 500, text: "<html>boom</html>" });
        await expect(listProjects("ws1")).rejects.toMatchObject({ status: 500, message: "unknown" });
        mockFetch({ status: 400, body: { error: 5 } });
        await expect(listProjects("ws1")).rejects.toMatchObject({ message: "unknown" });
    });

    it("returns undefined for 204", async () => {
        mockFetch({ status: 204 });
        await expect(resetAccount()).resolves.toBeUndefined();
    });
});

describe("request shape", () => {
    it("sends JSON requests with a JSON content type", async () => {
        const calls = mockFetch({ body: [] });
        await listProjects("ws1");
        expect(calls[0].url).toBe("/api/w/ws1/projects");
        expect(calls[0].init?.headers).toEqual({ "Content-Type": "application/json" });
    });

    it("encodes search queries", async () => {
        const calls = mockFetch({ body: { projects: [], plans: [], tasks: [], resources: [] } });
        await search("ws1", "a b&c");
        expect(calls[0].url).toBe("/api/w/ws1/search?q=a+b%26c");
    });
});

describe("DTO mapping", () => {
    it("maps the workspace", async () => {
        mockFetch({ body: { id: "w", name: "Home", user_name: "ann" } });
        expect(await getWorkspace("ws1")).toEqual({ id: "w", name: "Home", username: "ann" });
    });

    it("maps tasks to camelCase with parsed dates and defaults", async () => {
        mockFetch({ body: [taskDto] });
        const [task] = await listUpcomingTasks("ws1");
        expect(task).toMatchObject({
            id: "t1",
            projectId: "p1",
            projectName: "Proj",
            planId: "pl1",
            statusId: "s1",
            priority: "high",
            number: 3,
            labelIds: [],
            startDate: null,
            completedAt: null,
            subtaskCount: 0,
            doneSubtaskCount: 0,
            commentCount: 0,
        });
        expect(task.dueDate).toEqual(new Date("2026-06-15T00:00:00Z"));
        expect(task.createdAt).toEqual(new Date("2026-01-01T00:00:00Z"));
    });

    it("maps plan tasks with counts", async () => {
        const calls = mockFetch({
            body: [{ ...taskDto, subtask_count: 4, done_subtask_count: 1, comment_count: 2, label_ids: ["l1"], completed_at: "2026-02-01T00:00:00Z" }],
        });
        const [task] = await listPlanTasks("ws1", "p1", "pl1");
        expect(calls[0].url).toBe("/api/w/ws1/projects/p1/plans/pl1/tasks");
        expect(task).toMatchObject({ subtaskCount: 4, doneSubtaskCount: 1, commentCount: 2, labelIds: ["l1"] });
        expect(task.completedAt).toEqual(new Date("2026-02-01T00:00:00Z"));
    });

    it("maps resources", async () => {
        mockFetch({
            body: [{
                id: "r", parent_id: null, kind: "file", name: "a.txt", mime_type: "text/plain", size: 3, is_text: true,
                revision: 2, created_at: "2026-01-01T00:00:00Z", updated_at: "2026-01-01T00:00:00Z",
                trashed_at: "2026-01-03T00:00:00Z", trashed_root_id: "r", is_repository: false,
            }],
        });
        const [resource] = await listResources("ws1");
        expect(resource).toMatchObject({ mimeType: "text/plain", isText: true, trashedRootId: "r", isRepository: false });
        expect(resource.trashedAt).toEqual(new Date("2026-01-03T00:00:00Z"));
    });

    it("maps the task activity log", async () => {
        mockFetch({ body: [{ id: "e", actor_id: "u", action: "renamed", details: { from: "a", to: "b" }, created_at: "2026-01-01T00:00:00Z" }] });
        expect(await listTaskActivity("ws1", "t1")).toEqual([
            { id: "e", action: "renamed", details: { from: "a", to: "b" }, createdAt: new Date("2026-01-01T00:00:00Z") },
        ]);
    });

    it("turns an empty parent id of a recent comment into null", async () => {
        mockFetch({
            body: [{ id: "c", task_id: "t", task_title: "T", project_id: "p", plan_id: "pl", parent_id: "", author_name: "A", body: "hi", created_at: "2026-01-01T00:00:00Z" }],
        });
        const [comment] = await listRecentComments("ws1", new Date());
        expect(comment.parentId).toBeNull();
    });

    it("maps repository commits", async () => {
        const calls = mockFetch({
            body: [{ sha: "s", parents: ["p"], message: "m", author_name: "A", author_login: "a", avatar_url: "u", date: "2026-01-01T00:00:00Z", html_url: "h" }],
        });
        const [commit] = await listRepoCommits("ws1", "r1", 2);
        expect(calls[0].url).toBe("/api/w/ws1/resources/r1/repository/commits?page=2");
        expect(commit).toMatchObject({ sha: "s", parents: ["p"], authorName: "A", avatarUrl: "u", htmlUrl: "h" });
    });
});

describe("request bodies", () => {
    it("creates a task with defaults and ISO dates", async () => {
        const calls = mockFetch({ body: taskDto });
        await createTask("ws1", "p1", { title: "T", dueDate: new Date("2026-06-15T00:00:00Z") });
        expect(calls[0].url).toBe("/api/w/ws1/projects/p1/tasks");
        expect(calls[0].init?.method).toBe("POST");
        expect(jsonBody(calls[0])).toEqual({
            title: "T",
            description: "",
            due_date: "2026-06-15T00:00:00.000Z",
            start_date: null,
            priority: "none",
            plan_id: "",
            status_id: "",
        });
    });

    it("updateTask sends only the given fields and null clears dates", async () => {
        const calls = mockFetch({ body: taskDto });
        await updateTask("ws1", "t1", { title: "New", dueDate: null, labelIds: ["l1"] });
        expect(calls[0].init?.method).toBe("PATCH");
        expect(jsonBody(calls[0])).toEqual({ title: "New", due_date: null, label_ids: ["l1"] });
    });

    it("moveTask sends the status and index", async () => {
        const calls = mockFetch({ status: 204 });
        await moveTask("ws1", "t1", { statusId: "s2", index: 3 });
        expect(calls[0].url).toBe("/api/w/ws1/tasks/t1/move");
        expect(jsonBody(calls[0])).toEqual({ status_id: "s2", index: 3 });
    });

    it("updateUserSettings sends only what changed, in snake_case", async () => {
        const calls = mockFetch({
            body: {
                autosave_enabled: true, autosave_delay_ms: 1000, hide_done: false, done_to_bottom: false,
                status_names: { todo: "A", in_progress: "B", done: "C" },
                notifications: { due_soon: true, reminder: "1d", overdue: true, comments: false, sound: false },
                repositories_auto_update: true, ai_instructions: "",
            },
        });
        await updateUserSettings({
            hideDone: true,
            notifications: { reminder: "1w", sound: true },
            statusNames: { todo: "Open" },
            aiInstructions: "be brief",
        });
        expect(jsonBody(calls[0])).toEqual({
            hide_done: true,
            status_names: { todo: "Open" },
            notifications: { reminder: "1w", sound: true },
            ai_instructions: "be brief",
        });
    });

    it("sends the reset options", async () => {
        const calls = mockFetch({ status: 204 });
        await resetAccount({ aiChats: true, aiConnections: false });
        expect(jsonBody(calls[0])).toEqual({ ai_chats: true, ai_connections: false });
    });

    it("formats the 'since' of recent comments without milliseconds", async () => {
        const calls = mockFetch({ body: [] });
        await listRecentComments("ws1", new Date("2026-06-15T10:20:30.456Z"));
        expect(calls[0].url).toBe("/api/w/ws1/comments/recent?since=2026-06-15T10%3A20%3A30Z");
    });

    it("adds a repository keeping both on a name conflict", async () => {
        const calls = mockFetch({
            body: { id: "r", parent_id: null, kind: "folder", name: "x", mime_type: "", size: 0, is_text: false, revision: 1, created_at: "2026-01-01T00:00:00Z", updated_at: "2026-01-01T00:00:00Z", trashed_at: null, trashed_root_id: null, is_repository: true },
        });
        await addRepository("ws1", { parentId: "f", fullName: "me/repo" });
        expect(jsonBody(calls[0])).toEqual({ parent_id: "f", full_name: "me/repo", on_conflict: "keep_both" });
    });
});

describe("resource files", () => {
    it("builds content urls with the revision and download flag", () => {
        expect(resourceContentUrl("ws1", { id: "r", revision: 4 })).toBe("/api/w/ws1/resources/r/content?v=4");
        expect(resourceContentUrl("ws1", { id: "r", revision: 4 }, true)).toBe("/api/w/ws1/resources/r/content?v=4&download=1");
        expect(repoContentUrl("ws1", "r", "src/a b.ts", "abc")).toBe("/api/w/ws1/resources/r/repository/content?path=src%2Fa+b.ts&v=abc");
    });

    it("uploads the file as the body with its own type", async () => {
        const calls = mockFetch({ body: { id: "r", parent_id: "f", kind: "file", name: "a.txt", mime_type: "text/plain", size: 1, is_text: true, revision: 1, created_at: "2026-01-01T00:00:00Z", updated_at: "2026-01-01T00:00:00Z", trashed_at: null, trashed_root_id: null, is_repository: false } });
        const file = new File(["x"], "a.txt", { type: "text/plain" });
        await uploadFile("ws1", "f", file, "replace");
        expect(calls[0].url).toBe("/api/w/ws1/resources/upload?name=a.txt&on_conflict=replace&parent_id=f");
        expect(calls[0].init?.headers).toEqual({ "Content-Type": "text/plain" });
        expect(calls[0].init?.body).toBe(file);
    });

    it("omits parent_id at the top and the content type for unknown files", async () => {
        const calls = mockFetch({ body: { id: "r", parent_id: null, kind: "file", name: "a", mime_type: "", size: 1, is_text: false, revision: 1, created_at: "2026-01-01T00:00:00Z", updated_at: "2026-01-01T00:00:00Z", trashed_at: null, trashed_root_id: null, is_repository: false } });
        await uploadFile("ws1", null, new File(["x"], "a"), "fail", "renamed");
        expect(calls[0].url).toBe("/api/w/ws1/resources/upload?name=renamed&on_conflict=fail");
        expect(calls[0].init?.headers).toBeUndefined();
    });

    it("saves text against a revision and surfaces a stale save", async () => {
        const calls = mockFetch({ status: 409, body: { error: "stale" } });
        await expect(saveResourceText("ws1", "r", 2, "hi")).rejects.toMatchObject({ status: 409, message: "stale" });
        expect(calls[0].url).toBe("/api/w/ws1/resources/r/content?revision=2");
        expect(calls[0].init).toMatchObject({ method: "PUT", body: "hi" });
    });

    it("reads text and reports errors", async () => {
        mockFetch({ text: "hello" });
        expect(await readResourceText("ws1", { id: "r", revision: 1 })).toBe("hello");
        mockFetch({ status: 404, body: { error: "not_found" } });
        await expect(readResourceText("ws1", { id: "r", revision: 1 })).rejects.toMatchObject({ status: 404, message: "not_found" });
    });

    it("imports an archive and maps the result", async () => {
        const calls = mockFetch({ body: { restored: true, added: { projects: 1 }, existing: 2, renamed: 3, missing_files: ["a"] } });
        const result = await importAccount(new File(["zip"], "x.zip"));
        expect(calls[0].init?.headers).toEqual({ "Content-Type": "application/zip" });
        expect(result).toEqual({ restored: true, added: { projects: 1 }, existing: 2, renamed: 3, missingFiles: ["a"] });
    });
});

describe("AI endpoints", () => {
    it("creates a connection with an empty key by default", async () => {
        const dto = { id: "c", name: "Local", provider: "openai_compatible", preset: "ollama", base_url: "http://x", has_key: false, created_at: "2026-01-01T00:00:00Z", updated_at: "2026-01-01T00:00:00Z" };
        const calls = mockFetch({ body: dto });
        const connection = await createAiConnection({ name: "Local", preset: "ollama", baseUrl: "http://x" });
        expect(jsonBody(calls[0])).toEqual({ name: "Local", preset: "ollama", base_url: "http://x", api_key: "" });
        expect(connection).toMatchObject({ baseUrl: "http://x", hasKey: false, preset: "ollama" });
    });

    it("leaves unset connection fields out of the update body", async () => {
        const dto = { id: "c", name: "n", provider: "anthropic", preset: "anthropic", base_url: "u", has_key: true, created_at: "2026-01-01T00:00:00Z", updated_at: "2026-01-01T00:00:00Z" };
        const calls = mockFetch({ body: dto });
        await updateAiConnection("c", { name: "n" });
        // JSON.stringify drops undefined fields.
        expect(jsonBody(calls[0])).toEqual({ name: "n" });
    });

    it("creates a chat with attachments and maps the result", async () => {
        const chat = { id: "ch", title: "Hi", connection_id: "c", model: "m", generating: true, created_at: "2026-01-01T00:00:00Z", updated_at: "2026-01-01T00:00:00Z" };
        const calls = mockFetch({ body: { chat, user_message: { id: "u" }, assistant_message: { id: "a" } } });
        const result = await createAiChat({
            connectionId: "c",
            model: "m",
            content: "Hi",
            attachments: [{ kind: "task", targetId: "t1", label: "T" }, { kind: "repo_file", targetId: "r", path: "a.go", label: "a.go" }],
        });
        expect(jsonBody(calls[0])).toEqual({
            connection_id: "c",
            model: "m",
            content: "Hi",
            attachments: [
                { kind: "task", target_id: "t1", path: "" },
                { kind: "repo_file", target_id: "r", path: "a.go" },
            ],
        });
        expect(result).toMatchObject({ userMessageId: "u", assistantMessageId: "a", chat: { id: "ch", generating: true } });
    });

    it("reads the active chat id", async () => {
        mockFetch({ body: { active_chat_id: "ch" } });
        expect(await getAiStatus()).toBe("ch");
        mockFetch({ body: { active_chat_id: null } });
        expect(await getAiStatus()).toBeNull();
    });
});
