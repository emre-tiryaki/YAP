import { describe, expect, it } from "vitest";
import type { RepoCommit } from "../../src/types/github";
import { layoutCommitGraph } from "../../src/util/commitGraph";

function commit(sha: string, ...parents: string[]): RepoCommit {
    return {
        sha,
        parents,
        message: sha,
        authorName: "a",
        authorLogin: "a",
        avatarUrl: "",
        date: new Date(0),
        htmlUrl: "",
    };
}

describe("layoutCommitGraph", () => {
    it("returns nothing for no commits", () => {
        expect(layoutCommitGraph([])).toEqual([]);
    });

    it("keeps a linear history in one lane", () => {
        const rows = layoutCommitGraph([commit("c", "b"), commit("b", "a"), commit("a")]);
        expect(rows.map((r) => r.column)).toEqual([0, 0, 0]);
        expect(rows.map((r) => r.below)).toEqual([["b"], ["a"], []]);
        expect(rows[0].into).toEqual([]);
        expect(rows[1].into).toEqual([0]);
        expect(rows[2].outOf).toEqual([]);
    });

    it("opens a lane for a merged branch and joins it at the fork", () => {
        // m merges b into main; a and b both descend from base.
        const rows = layoutCommitGraph([
            commit("m", "a", "b"),
            commit("a", "base"),
            commit("b", "base"),
            commit("base"),
        ]);
        expect(rows[0].outOf).toEqual([0, 1]);
        expect(rows[0].below).toEqual(["a", "b"]);
        expect(rows[1].column).toBe(0);
        expect(rows[2].column).toBe(1);
        // b's line bends back into the lane already waiting for base.
        expect(rows[2].outOf).toEqual([0]);
        expect(rows[2].below).toEqual(["base"]);
        expect(rows[3].into).toEqual([0]);
        expect(rows[3].below).toEqual([]);
    });

    it("gives a second branch tip its own lane and joins the parent's lane", () => {
        const rows = layoutCommitGraph([commit("x", "base"), commit("y", "base"), commit("base")]);
        expect(rows[0].column).toBe(0);
        expect(rows[1].column).toBe(1);
        expect(rows[1].above).toEqual(["base"]);
        expect(rows[1].outOf).toEqual([0]);
        expect(rows[1].below).toEqual(["base"]);
        expect(rows[2].into).toEqual([0]);
    });
});
