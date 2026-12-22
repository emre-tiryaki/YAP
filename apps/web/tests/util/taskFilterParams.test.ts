import { describe, expect, it } from "vitest";
import { filtersFromParams, paramsWithFilters } from "../../src/util/taskFilterParams";
import { emptyFilters } from "../../src/util/taskFilter";

describe("filtersFromParams", () => {
    it("returns the empty filters for no params", () => {
        expect(filtersFromParams(new URLSearchParams())).toEqual(emptyFilters);
    });

    it("reads comma lists and single values", () => {
        const params = new URLSearchParams("status=a,b&priority=high,low&label=x&due=today&done=open");
        expect(filtersFromParams(params)).toEqual({
            status: ["a", "b"],
            priority: ["high", "low"],
            labels: ["x"],
            due: "today",
            done: "open",
        });
    });

    it("drops unknown values and empty items", () => {
        const params = new URLSearchParams("status=a,,b&priority=high,bogus&due=never&done=maybe");
        expect(filtersFromParams(params)).toEqual({
            ...emptyFilters,
            status: ["a", "b"],
            priority: ["high"],
        });
    });
});

describe("paramsWithFilters", () => {
    it("writes filters and keeps other keys", () => {
        const next = paramsWithFilters(new URLSearchParams("view=kanban"), {
            status: ["a", "b"],
            priority: ["urgent"],
            labels: [],
            due: "overdue",
            done: "done",
        });
        expect(next.get("view")).toBe("kanban");
        expect(next.get("status")).toBe("a,b");
        expect(next.get("priority")).toBe("urgent");
        expect(next.has("label")).toBe(false);
        expect(next.get("due")).toBe("overdue");
        expect(next.get("done")).toBe("done");
    });

    it("removes keys of empty filters without touching the input", () => {
        const input = new URLSearchParams("status=a&done=open&due=today");
        const next = paramsWithFilters(input, emptyFilters);
        expect(next.toString()).toBe("");
        expect(input.get("status")).toBe("a");
    });

    it("round-trips", () => {
        const filters = { status: ["a"], priority: ["low" as const], labels: ["l"], due: "week" as const, done: "open" as const };
        expect(filtersFromParams(paramsWithFilters(new URLSearchParams(), filters))).toEqual(filters);
    });
});
