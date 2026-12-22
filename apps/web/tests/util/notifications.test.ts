import { beforeEach, describe, expect, it } from "vitest";
import { makeTask } from "../support/fixtures";
import type { Task } from "../../src/types/task";
import type { NotificationSettings } from "../../src/types/userSettings";
import {
    commentNotification,
    isDueSoon,
    isOverdue,
    readCommentsSince,
    takeUnsent,
    taskHref,
    taskNotifications,
    writeCommentsSince,
} from "../../src/util/notifications";

const t = (key: string) => key;
const settings: NotificationSettings = {
    dueSoon: true,
    reminder: "1d",
    overdue: true,
    comments: true,
    sound: false,
};

function task(overrides: Partial<Task> = {}): Task {
    return {
        ...makeTask(),
        projectId: "p1",
        projectName: "Project",
        planId: "pl1",
        ...overrides,
    };
}

describe("due windows", () => {
    const due = new Date(2026, 5, 15);

    it("is overdue only once the due day is over", () => {
        expect(isOverdue(due, new Date(2026, 5, 15, 23, 59))).toBe(false);
        expect(isOverdue(due, new Date(2026, 5, 16, 0, 0))).toBe(true);
    });
    it("is due soon from the reminder before the day start until the day ends", () => {
        expect(isDueSoon(due, "1d", new Date(2026, 5, 13, 23, 59))).toBe(false);
        expect(isDueSoon(due, "1d", new Date(2026, 5, 14, 0, 0))).toBe(true);
        expect(isDueSoon(due, "1h", new Date(2026, 5, 14, 22, 59))).toBe(false);
        expect(isDueSoon(due, "1h", new Date(2026, 5, 14, 23, 0))).toBe(true);
        expect(isDueSoon(due, "1w", new Date(2026, 5, 8, 0, 0))).toBe(true);
        expect(isDueSoon(due, "1d", new Date(2026, 5, 16, 0, 0))).toBe(false);
    });
});

describe("taskNotifications", () => {
    const now = new Date(2026, 5, 15, 9);
    const run = (tasks: Task[], s = settings) => taskNotifications("ws1", tasks, s, now, t, "en");

    it("notifies due-soon tasks with an id that includes the day and reminder", () => {
        const [n] = run([task({ id: "a", title: "Ship", dueDate: new Date(2026, 5, 15) })]);
        expect(n).toMatchObject({
            id: "due:a:2026-06-15:1d",
            kind: "dueSoon",
            title: "Ship",
            body: "notifications.dueToday · Project",
            href: "/w/ws1/projects/p1/plans/pl1?task=a",
        });
    });
    it("says tomorrow for the next day", () => {
        const [n] = run([task({ dueDate: new Date(2026, 5, 16) })]);
        expect(n.body.startsWith("notifications.dueTomorrow")).toBe(true);
    });
    it("skips completed and undated tasks and tasks outside the window", () => {
        expect(
            run([
                task({ dueDate: new Date(2026, 5, 15), completedAt: new Date() }),
                task({ dueDate: null }),
                task({ dueDate: new Date(2026, 5, 30) }),
            ]),
        ).toEqual([]);
    });
    it("sums overdue tasks up in one notification a day", () => {
        const overdue = ["a", "b", "c", "d"].map((id) =>
            task({ id, title: id.toUpperCase(), dueDate: new Date(2026, 5, 1) }),
        );
        const out = run(overdue);
        expect(out).toHaveLength(1);
        expect(out[0]).toMatchObject({
            id: "overdue:2026-06-15",
            kind: "overdue",
            body: "A, B, C, …",
            href: "/w/ws1/home",
        });
    });
    it("links a single overdue task directly", () => {
        const [n] = run([task({ id: "a", dueDate: new Date(2026, 5, 1) })]);
        expect(n.href).toBe("/w/ws1/projects/p1/plans/pl1?task=a");
        expect(n.body).toBe("Task");
    });
    it("respects the settings", () => {
        const tasks = [
            task({ id: "a", dueDate: new Date(2026, 5, 15) }),
            task({ id: "b", dueDate: new Date(2026, 5, 1) }),
        ];
        expect(run(tasks, { ...settings, dueSoon: false }).map((n) => n.kind)).toEqual(["overdue"]);
        expect(run(tasks, { ...settings, overdue: false }).map((n) => n.kind)).toEqual(["dueSoon"]);
    });
});

describe("commentNotification", () => {
    const comment = {
        id: "c1",
        taskId: "t1",
        taskTitle: "Task",
        projectId: "p1",
        planId: "pl1",
        parentId: null,
        authorName: "Ann",
        body: "  hello\n\n world ",
        createdAt: new Date(),
    };
    it("collapses whitespace and links the task", () => {
        const n = commentNotification("ws1", comment, t);
        expect(n.id).toBe("comment:c1");
        expect(n.body).toBe("hello world");
        expect(n.href).toBe(taskHref("ws1", { projectId: "p1", planId: "pl1", id: "t1" }));
    });
    it("links the parent task for a subtask comment", () => {
        expect(commentNotification("ws1", { ...comment, parentId: "top" }, t).href).toContain("task=top");
    });
    it("truncates long bodies", () => {
        const n = commentNotification("ws1", { ...comment, body: "x".repeat(200) }, t);
        expect(n.body).toBe(`${"x".repeat(140)}…`);
    });
});

describe("takeUnsent", () => {
    beforeEach(() => localStorage.clear());
    const n = (id: string) => ({ id, kind: "info" as const, title: id, body: "", href: null });

    it("returns each notification once", () => {
        expect(takeUnsent([n("a"), n("b")]).map((x) => x.id)).toEqual(["a", "b"]);
        expect(takeUnsent([n("a"), n("c")]).map((x) => x.id)).toEqual(["c"]);
        expect(takeUnsent([n("a")])).toEqual([]);
    });
    it("drops entries older than 30 days from storage", () => {
        const start = new Date("2026-01-01T00:00:00Z");
        takeUnsent([n("a")], start);
        const later = new Date(start.getTime() + 31 * 86_400_000);
        takeUnsent([n("b")], later);
        const stored = JSON.parse(localStorage.getItem("yap.notifications.sent") ?? "{}");
        expect(Object.keys(stored)).toEqual(["b"]);
    });
    it("survives corrupt storage", () => {
        localStorage.setItem("yap.notifications.sent", "{nope");
        expect(takeUnsent([n("a")])).toHaveLength(1);
    });
    it("does nothing for an empty list", () => {
        expect(takeUnsent([])).toEqual([]);
        expect(localStorage.getItem("yap.notifications.sent")).toBeNull();
    });
});

describe("comments since", () => {
    beforeEach(() => localStorage.clear());
    it("round-trips and clears", () => {
        expect(readCommentsSince()).toBeNull();
        const date = new Date("2026-06-15T10:00:00Z");
        writeCommentsSince(date);
        expect(readCommentsSince()).toEqual(date);
        writeCommentsSince(null);
        expect(readCommentsSince()).toBeNull();
    });
    it("ignores an invalid value", () => {
        localStorage.setItem("yap.notifications.since", "garbage");
        expect(readCommentsSince()).toBeNull();
    });
});
