import { describe, expect, it } from "vitest";
import type { SearchResults } from "../../src/types/search";
import { toSearchGroups } from "../../src/util/searchHits";

const t = (key: string) => key;
const empty: SearchResults = { projects: [], plans: [], tasks: [], resources: [] };

describe("toSearchGroups", () => {
    it("leaves out empty groups", () => {
        expect(toSearchGroups("ws1", empty, t as never)).toEqual([]);
    });

    it("lists projects, plans, tasks, resources in that order with links", () => {
        const groups = toSearchGroups("ws1", 
            {
                projects: [{ id: "p", name: "Proj", icon: "" }],
                plans: [{ id: "pl", projectId: "p", projectName: "Proj", name: "Plan", icon: "🚀" }],
                tasks: [
                    { id: "t", projectId: "p", projectName: "Proj", planId: "pl", planName: "Plan", parentId: null, title: "Task", done: false },
                    { id: "s", projectId: "p", projectName: "Proj", planId: "pl", planName: "Plan", parentId: "t", title: "Sub", done: true },
                ],
                resources: [
                    { id: "r", parentId: null, parentName: null, kind: "file", name: "a.txt", mimeType: "text/plain", isText: true },
                    { id: "r2", parentId: "f", parentName: "Docs", kind: "file", name: "b.txt", mimeType: "text/plain", isText: true },
                ],
            },
            t as never,
        );
        expect(groups.map((g) => g.title)).toEqual(["search.projects", "search.plans", "search.tasks", "search.resources"]);
        const hits = groups.flatMap((g) => g.hits);
        expect(hits.map((h) => h.href)).toEqual([
            "/w/ws1/projects/p",
            "/w/ws1/projects/p/plans/pl",
            "/w/ws1/projects/p/plans/pl?task=t",
            "/w/ws1/projects/p/plans/pl?task=t",
            "/w/ws1/resources/r",
            "/w/ws1/resources/r2",
        ]);
        const [, , task, sub] = hits;
        expect(task.detail).toBe("Proj › Plan");
        expect(task.muted).toBe(false);
        expect(sub.detail).toBe("Proj › Plan · search.subtask");
        expect(sub.muted).toBe(true);
        expect(hits[4].detail).toBe("sidebar.resources");
        expect(hits[5].detail).toBe("Docs");
    });
});
