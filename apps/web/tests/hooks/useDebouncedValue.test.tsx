import { act, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { useDebouncedValue } from "../../src/hooks/useDebouncedValue";

beforeEach(() => vi.useFakeTimers());
afterEach(() => vi.useRealTimers());

describe("useDebouncedValue", () => {
    it("starts with the value and follows it after the delay", () => {
        const { result, rerender } = renderHook(({ v }) => useDebouncedValue(v, 200), {
            initialProps: { v: "a" },
        });
        expect(result.current).toBe("a");
        rerender({ v: "b" });
        act(() => void vi.advanceTimersByTime(199));
        expect(result.current).toBe("a");
        act(() => void vi.advanceTimersByTime(1));
        expect(result.current).toBe("b");
    });

    it("restarts the wait on every change", () => {
        const { result, rerender } = renderHook(({ v }) => useDebouncedValue(v, 200), {
            initialProps: { v: "a" },
        });
        rerender({ v: "b" });
        act(() => void vi.advanceTimersByTime(150));
        rerender({ v: "c" });
        act(() => void vi.advanceTimersByTime(150));
        expect(result.current).toBe("a");
        act(() => void vi.advanceTimersByTime(50));
        expect(result.current).toBe("c");
    });
});
