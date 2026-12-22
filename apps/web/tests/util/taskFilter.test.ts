import { describe, expect, it } from "vitest";
import { makeStatus, makeTask } from "../support/fixtures";
import type { GroupContext } from "../../src/util/taskFilter";
import {
    emptyFilters,
    filterTasks,
    groupTasks,
    hasActiveFilters,
    orderTasks,
} from "../../src/util/taskFilter";

const now = new Date(2026, 5, 15, 12);

describe("hasActiveFilters", () => {
    it("is false for the empty filters", () => {
        expect(hasActiveFilters(emptyFilters)).toBe(false);
    });
    it.each([
        { status: ["s1"] },
        { priority: ["high" as const] },
        { labels: ["l1"] },
        { due: "today" as const },
        { done: "open" as const },
    ])("is true for %j", (patch) => {
        expect(hasActiveFilters({ ...emptyFilters, ...patch })).toBe(true);
    });
});

describe("filterTasks", () => {
    const tasks = [
        makeTask({ id: "a", statusId: "s1", priority: "high", labelIds: ["l1"], dueDate: new Date(2026, 5, 10) }),
        makeTask({ id: "b", statusId: "s2", priority: "low", dueDate: new Date(2026, 5, 15) }),
        makeTask({ id: "c", statusId: "s2", priority: "none", completedAt: new Date(), dueDate: new Date(2026, 5, 10) }),
        makeTask({ id: "d", statusId: "s1", dueDate: new Date(2026, 5, 18) }),
        makeTask({ id: "e", statusId: "s1", dueDate: new Date(2026, 5, 30) }),
        makeTask({ id: "f", statusId: "s1" }),
    ];
    const ids = (filters: Partial<typeof emptyFilters>) =>
        filterTasks(tasks, { ...emptyFilters, ...filters }, now).map((t) => t.id);

    it("keeps everything without filters", () => {
        expect(ids({})).toEqual(["a", "b", "c", "d", "e", "f"]);
    });
    it("filters by status, priority and label", () => {
        expect(ids({ status: ["s2"] })).toEqual(["b", "c"]);
        expect(ids({ priority: ["high", "low"] })).toEqual(["a", "b"]);
        expect(ids({ labels: ["l1", "l9"] })).toEqual(["a"]);
    });
    it("filters by done state", () => {
        expect(ids({ done: "done" })).toEqual(["c"]);
        expect(ids({ done: "open" })).toEqual(["a", "b", "d", "e", "f"]);
    });
    it("overdue ignores completed tasks", () => {
        expect(ids({ due: "overdue" })).toEqual(["a"]);
    });
    it("today, week and none", () => {
        expect(ids({ due: "today" })).toEqual(["b"]);
        expect(ids({ due: "week" })).toEqual(["b", "d"]);
        expect(ids({ due: "none" })).toEqual(["f"]);
    });
    it("combines filters with AND", () => {
        expect(ids({ status: ["s1"], due: "overdue" })).toEqual(["a"]);
    });
});

describe("orderTasks", () => {
    const a = makeTask({ id: "a", title: "Task 10", priority: "low", createdAt: new Date(3), updatedAt: new Date(1), dueDate: new Date(300) });
    const b = makeTask({ id: "b", title: "task 2", priority: "urgent", createdAt: new Date(1), updatedAt: new Date(3), dueDate: null });
    const c = makeTask({ id: "c", title: "Alpha", priority: "none", createdAt: new Date(2), updatedAt: new Date(2), dueDate: new Date(100) });
    const order = (by: Parameters<typeof orderTasks>[1], dir: "asc" | "desc") =>
        orderTasks([a, b, c], by, dir).map((t) => t.id);

    it("keeps the given order for manual", () => {
        expect(order("manual", "desc")).toEqual(["a", "b", "c"]);
    });
    it("sorts by created and updated", () => {
        expect(order("created", "asc")).toEqual(["b", "c", "a"]);
        expect(order("updated", "desc")).toEqual(["b", "c", "a"]);
    });
    it("sorts priority with urgent first when ascending", () => {
        expect(order("priority", "asc")).toEqual(["b", "a", "c"]);
        expect(order("priority", "desc")).toEqual(["c", "a", "b"]);
    });
    it("sorts titles naturally and case-insensitively", () => {
        expect(order("title", "asc")).toEqual(["c", "b", "a"]);
    });
    it("puts undated tasks last in both directions", () => {
        expect(order("due", "asc")).toEqual(["c", "a", "b"]);
        expect(order("due", "desc")).toEqual(["a", "c", "b"]);
    });
    it("does not mutate the input", () => {
        const input = [a, b, c];
        orderTasks(input, "title", "asc");
        expect(input.map((t) => t.id)).toEqual(["a", "b", "c"]);
    });
});

describe("groupTasks", () => {
    const statuses = [makeStatus({ id: "s1", title: "Todo" }), makeStatus({ id: "s2", title: "Doing" })];
    const context: GroupContext = {
        statuses,
        labels: [{ id: "l1", projectId: "p1", name: "Bug", color: "red", position: "a0" }],
        names: {
            all: "All",
            noLabel: "No label",
            priority: { urgent: "Urgent", high: "High", medium: "Medium", low: "Low", none: "None" },
            due: { overdue: "Overdue", today: "Today", week: "Week", later: "Later", none: "No date" },
        },
    };
    const tasks = [
        makeTask({ id: "a", statusId: "s1", labelIds: ["l1"], priority: "high", dueDate: new Date(2026, 5, 1) }),
        makeTask({ id: "b", statusId: "s1", priority: "high", dueDate: new Date(2026, 5, 15) }),
        makeTask({ id: "c", statusId: "s1", dueDate: new Date(2026, 5, 17), completedAt: new Date() }),
    ];
    const show = { showEmptyGroups: false };

    it("groups by status and hides empty groups", () => {
        const groups = groupTasks(tasks, { ...show, groupBy: "status" }, context, now);
        expect(groups.map((g) => g.id)).toEqual(["s1"]);
        expect(groups[0].status).toEqual(statuses[0]);
    });
    it("shows empty groups when asked", () => {
        const groups = groupTasks(tasks, { groupBy: "status", showEmptyGroups: true }, context, now);
        expect(groups.map((g) => g.id)).toEqual(["s1", "s2"]);
    });
    it("groups by priority", () => {
        const groups = groupTasks(tasks, { ...show, groupBy: "priority" }, context, now);
        expect(groups.map((g) => [g.label, g.tasks.length])).toEqual([["High", 2], ["None", 1]]);
    });
    it("groups by label with a no-label group", () => {
        const groups = groupTasks(tasks, { ...show, groupBy: "label" }, context, now);
        expect(groups.map((g) => [g.id, g.tasks.map((t) => t.id)])).toEqual([
            ["label:l1", ["a"]],
            ["label:none", ["b", "c"]],
        ]);
    });
    it("groups by due bucket; completed past tasks are not overdue", () => {
        const done = makeTask({ id: "d", dueDate: new Date(2026, 5, 1), completedAt: new Date() });
        const groups = groupTasks([...tasks, done], { ...show, groupBy: "due" }, context, now);
        expect(groups.map((g) => [g.id, g.tasks.map((t) => t.id)])).toEqual([
            ["due:overdue", ["a"]],
            ["due:today", ["b"]],
            ["due:week", ["c"]],
            ["due:later", ["d"]],
        ]);
    });
    it("returns one group for none, even when empty", () => {
        const groups = groupTasks([], { ...show, groupBy: "none" }, context, now);
        expect(groups).toHaveLength(1);
        expect(groups[0].id).toBe("all");
    });
});
