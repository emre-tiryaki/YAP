import { act, renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { Pin } from "../../src/types/pin";

const project: Pin = { kind: "project", id: "p1", label: "Alpha", href: "/projects/p1" };
const task: Pin = { kind: "task", id: "t1", label: "Do it", href: "/x", projectId: "p1" };

// The store caches in module state, so every test gets a fresh module.
async function load() {
    vi.resetModules();
    return import("../../src/hooks/usePins");
}

beforeEach(() => localStorage.clear());

describe("isPin", () => {
    it("accepts well-formed pins only", async () => {
        const { isPin } = await load();
        expect(isPin(project)).toBe(true);
        expect(isPin({ ...project, kind: "other" })).toBe(false);
        expect(isPin({ ...project, id: 1 })).toBe(false);
        expect(isPin(null)).toBe(false);
        expect(isPin("pin")).toBe(false);
    });
});

describe("usePins", () => {
    it("starts empty and toggles a pin on and off", async () => {
        const { usePins, togglePin } = await load();
        const { result } = renderHook(() => usePins());
        expect(result.current.pins).toEqual([]);
        act(() => togglePin(project));
        expect(result.current.pins).toEqual([project]);
        expect(result.current.isPinned("project", "p1")).toBe(true);
        expect(result.current.isPinned("task", "p1")).toBe(false);
        act(() => togglePin(project));
        expect(result.current.pins).toEqual([]);
    });

    it("addPin ignores duplicates", async () => {
        const { usePins, addPin } = await load();
        const { result } = renderHook(() => usePins());
        act(() => {
            addPin(project);
            addPin(project);
        });
        expect(result.current.pins).toHaveLength(1);
    });

    it("unpinWhere removes matching pins", async () => {
        const { usePins, addPin, unpinWhere } = await load();
        const { result } = renderHook(() => usePins());
        act(() => {
            addPin(project);
            addPin(task);
            unpinWhere((pin) => pin.projectId === "p1");
        });
        expect(result.current.pins).toEqual([project]);
    });

    it("relabelPin renames in place and is a no-op when unchanged", async () => {
        const { usePins, addPin, relabelPin } = await load();
        const { result } = renderHook(() => usePins());
        act(() => addPin(project));
        const before = result.current.pins;
        act(() => relabelPin("project", "p1", "Alpha"));
        expect(result.current.pins).toBe(before);
        act(() => relabelPin("project", "p1", "Beta"));
        expect(result.current.pins[0].label).toBe("Beta");
    });

    it("persists to localStorage and ignores junk when reading", async () => {
        localStorage.setItem("yap.pins", JSON.stringify([project, { kind: "bad" }]));
        const { usePins, togglePin } = await load();
        const { result } = renderHook(() => usePins());
        expect(result.current.pins).toEqual([project]);
        act(() => togglePin(task));
        expect(JSON.parse(localStorage.getItem("yap.pins") ?? "[]")).toEqual([project, task]);
    });

    it("survives corrupt storage", async () => {
        localStorage.setItem("yap.pins", "{nope");
        const { usePins } = await load();
        expect(renderHook(() => usePins()).result.current.pins).toEqual([]);
    });

    it("follows changes made in another tab", async () => {
        const { usePins } = await load();
        const { result } = renderHook(() => usePins());
        localStorage.setItem("yap.pins", JSON.stringify([project]));
        act(() => {
            window.dispatchEvent(new StorageEvent("storage", { key: "yap.pins" }));
        });
        expect(result.current.pins).toEqual([project]);
    });
});
