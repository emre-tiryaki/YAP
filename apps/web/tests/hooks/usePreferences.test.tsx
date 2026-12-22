import { act, renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

async function load() {
    vi.resetModules();
    return import("../../src/hooks/usePreferences");
}

function store(value: unknown) {
    localStorage.setItem("yap.preferences", JSON.stringify(value));
}

beforeEach(() => localStorage.clear());

describe("preferences", () => {
    it("uses defaults when nothing is stored", async () => {
        const { getPreferences } = await load();
        expect(getPreferences()).toMatchObject({
            weekStart: "monday",
            dateFormat: "dmy",
            timeFormat: "24h",
            theme: "system",
            shortcutsEnabled: true,
            background: { kind: "none" },
            planDisplay: {},
        });
    });

    it("picks the language from the browser by default", async () => {
        vi.spyOn(navigator, "language", "get").mockReturnValue("tr-TR");
        expect((await load()).getPreferences().language).toBe("tr");
        vi.spyOn(navigator, "language", "get").mockReturnValue("de-DE");
        expect((await load()).getPreferences().language).toBe("en");
    });

    it("falls back per field for invalid values", async () => {
        store({ theme: "neon", weekStart: "sunday", shortcutsEnabled: "yes", accent: "blue" });
        const prefs = (await load()).getPreferences();
        expect(prefs).toMatchObject({ theme: "system", weekStart: "sunday", shortcutsEnabled: true, accent: "blue" });
    });

    it("clamps the sidebar width and font sizes", async () => {
        store({ sidebarWidth: 9999, documentFontSize: 2, codeFontSize: 15.4 });
        const prefs = (await load()).getPreferences();
        expect(prefs.sidebarWidth).toBe(360);
        expect(prefs.documentFontSize).toBe(12);
        expect(prefs.codeFontSize).toBe(15);
        store({ sidebarWidth: 1 });
        expect((await load()).getPreferences().sidebarWidth).toBe(220);
    });

    it("survives corrupt storage", async () => {
        localStorage.setItem("yap.preferences", "{nope");
        expect((await load()).getPreferences().theme).toBe("system");
    });

    it.each([
        [{ kind: "color", color: "sage" }, { kind: "color", color: "sage" }],
        [{ kind: "color", color: "nope" }, { kind: "none" }],
        [{ kind: "customColor", color: "#aabbcc" }, { kind: "customColor", color: "#aabbcc" }],
        [{ kind: "customColor", color: "red" }, { kind: "none" }],
        [{ kind: "custom", tint: "#112233", version: 3 }, { kind: "custom", tint: "#112233", version: 3 }],
        [{ kind: "custom", tint: "#112233" }, { kind: "none" }],
        [{ kind: "image", image: "missing" }, { kind: "none" }],
        ["junk", { kind: "none" }],
    ])("validates background %j", async (input, expected) => {
        store({ background: input });
        expect((await load()).getPreferences().background).toEqual(expected);
    });

    it("sanitizes the per-plan display options", async () => {
        store({
            planDisplay: {
                p1: { groupBy: "due", orderBy: "bogus", orderDir: "desc", properties: ["status", "nope", "dueDate"], showEmptyGroups: false },
                p2: "junk",
                p3: {},
            },
        });
        const { planDisplay } = (await load()).getPreferences();
        expect(planDisplay.p1).toEqual({
            groupBy: "due",
            orderBy: "manual",
            orderDir: "desc",
            properties: ["status", "dueDate"],
            showEmptyGroups: false,
        });
        expect(planDisplay.p2).toBeUndefined();
        expect(planDisplay.p3.groupBy).toBe("status");
    });

    it("updates, persists and notifies subscribers", async () => {
        const { usePreferences, updatePreferences } = await load();
        const { result } = renderHook(() => usePreferences());
        act(() => updatePreferences({ theme: "dark" }));
        expect(result.current.theme).toBe("dark");
        expect(JSON.parse(localStorage.getItem("yap.preferences") ?? "{}").theme).toBe("dark");
    });

    it("follows changes made in another tab", async () => {
        const { usePreferences } = await load();
        const { result } = renderHook(() => usePreferences());
        store({ theme: "light" });
        act(() => {
            window.dispatchEvent(new StorageEvent("storage", { key: "yap.preferences" }));
        });
        expect(result.current.theme).toBe("light");
    });
});
