import { act, renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { AppNotification } from "../../src/types/notification";

const toast = (id: string): AppNotification => ({ id, kind: "comment", title: id, body: "", href: null });

async function load() {
    vi.resetModules();
    return import("../../src/hooks/useToasts");
}

beforeEach(() => vi.useRealTimers());

describe("useToasts", () => {
    it("adds, dismisses and keeps only the newest four", async () => {
        const { useToasts, pushToasts, dismissToast } = await load();
        const { result } = renderHook(() => useToasts());
        act(() => pushToasts(["a", "b", "c", "d", "e"].map(toast)));
        expect(result.current.map((t) => t.id)).toEqual(["b", "c", "d", "e"]);
        act(() => dismissToast("c"));
        expect(result.current.map((t) => t.id)).toEqual(["b", "d", "e"]);
    });

    it("ignores an empty push", async () => {
        const { useToasts, pushToasts } = await load();
        const { result } = renderHook(() => useToasts());
        const before = result.current;
        act(() => pushToasts([]));
        expect(result.current).toBe(before);
    });

    it("pushes an info toast", async () => {
        const { useToasts, pushInfoToast } = await load();
        const { result } = renderHook(() => useToasts());
        act(() => pushInfoToast("Copied", "Link"));
        expect(result.current[0]).toMatchObject({ kind: "info", title: "Copied", body: "Link", href: null });
    });
});
