import { describe, expect, it } from "vitest";
import { arrangeTasks, dragIdOf, storedIndex } from "../../src/util/taskView";

const open = (id: string) => ({ id, completedAt: null });
const done = (id: string) => ({ id, completedAt: new Date() });

describe("arrangeTasks", () => {
    const tasks = [open("a"), done("b"), open("c"), done("d")];
    const ids = (list: { id: string }[]) => list.map((t) => t.id);

    it("keeps order by default", () => {
        expect(ids(arrangeTasks(tasks, { hideDone: false, doneToBottom: false }))).toEqual(["a", "b", "c", "d"]);
    });
    it("hides done tasks", () => {
        expect(ids(arrangeTasks(tasks, { hideDone: true, doneToBottom: true }))).toEqual(["a", "c"]);
    });
    it("moves done tasks to the bottom, stably", () => {
        expect(ids(arrangeTasks(tasks, { hideDone: false, doneToBottom: true }))).toEqual(["a", "c", "b", "d"]);
    });
});

describe("storedIndex", () => {
    // Stored order: a b c d; b and d are done.
    const siblings = [open("a"), done("b"), open("c"), done("d")];

    it("anchors after the previous task of the same group", () => {
        // Dropped open task x between a and c in the displayed list [a, c, x?]
        expect(storedIndex(["a", "x", "c"], "x", open("x"), siblings)).toBe(1);
    });
    it("anchors before the next task when the previous is in another group", () => {
        // Open x dropped right after done b (displayed with done to the bottom of nothing).
        expect(storedIndex(["b", "x", "c"], "x", open("x"), siblings)).toBe(2);
    });
    it("falls back to after the previous task", () => {
        expect(storedIndex(["a", "b", "x"], "x", open("x"), siblings)).toBe(2);
    });
    it("goes to the end when it has no neighbours", () => {
        expect(storedIndex(["x"], "x", open("x"), siblings)).toBe(4);
    });
    it("goes first when the next neighbour is the first sibling", () => {
        expect(storedIndex(["x", "a"], "x", open("x"), siblings)).toBe(0);
    });
});

describe("dragIdOf", () => {
    it("is unique per group when plain", () => {
        expect(dragIdOf(true, "g", "t")).toBe("g|t");
        expect(dragIdOf(false, "g", "t")).toBe("t");
    });
});
