import { describe, expect, it } from "vitest";
import type { TaskEvent } from "../../src/types/taskActivity";
import { describeEvent } from "../../src/util/taskEvents";

const messages: Record<string, string> = {
    "task.event.none": "none",
    "task.event.renamed": "Renamed from {from} to {to}",
    "task.event.status_changed": "Status {from} -> {to}",
    "task.event.priority_changed": "Priority {from} -> {to}",
    "task.event.due_changed": "Due {from} -> {to}",
    "task.event.relation_added": "Added {kind} {task}",
    "task.event.relation_removed": "Removed {kind} {task}",
    "task.event.done": "Done",
    "task.priority.high": "High",
    "task.relation.blocking": "blocking",
    "task.relation.relates": "relates to",
};
const t = (key: string) => messages[key] ?? key;
const fmt = (d: Date) => d.toISOString().slice(0, 10);

function event(action: TaskEvent["action"], details: Record<string, string> = {}): TaskEvent {
    return { id: "e", action, details, createdAt: new Date() };
}
const describe_ = (e: TaskEvent) => describeEvent(e, t as never, fmt);

describe("describeEvent", () => {
    it("fills from and to", () => {
        expect(describe_(event("renamed", { from: "A", to: "B" }))).toBe("Renamed from A to B");
        expect(describe_(event("status_changed", { from: "Todo", to: "Doing" }))).toBe("Status Todo -> Doing");
    });
    it("shows none for missing values", () => {
        expect(describe_(event("status_changed", { to: "Doing" }))).toBe("Status none -> Doing");
    });
    it("translates known priorities and falls back to none", () => {
        expect(describe_(event("priority_changed", { from: "high", to: "bogus" }))).toBe("Priority High -> none");
    });
    it("formats dates", () => {
        expect(describe_(event("due_changed", { from: "2026-03-01T00:00:00Z" }))).toBe("Due 2026-03-01 -> none");
    });
    it("describes relations, defaulting to relates", () => {
        expect(describe_(event("relation_added", { kind: "blocking", task: "X" }))).toBe("Added blocking X");
        expect(describe_(event("relation_removed", { task: "X" }))).toBe("Removed relates to X");
    });
    it("falls back to the plain action key", () => {
        expect(describe_(event("done"))).toBe("Done");
    });
});
