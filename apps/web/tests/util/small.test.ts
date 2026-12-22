import { describe, expect, it, vi } from "vitest";
import type { KeyboardEvent } from "react";
import { initials } from "../../src/util/accent";
import { labelColors, labelDotClass } from "../../src/util/labelColors";
import { priorities, priorityInfo } from "../../src/util/priority";
import { shortcutGroups } from "../../src/util/shortcuts";
import { statusColors } from "../../src/util/statusColors";
import { submitOnModEnter } from "../../src/util/submitOnModEnter";
import { taskKey } from "../../src/util/taskKey";

describe("taskKey", () => {
    it("joins identifier and number", () => {
        expect(taskKey("ABC", 12)).toBe("ABC-12");
    });
    it("is empty while either is missing", () => {
        expect(taskKey("", 12)).toBe("");
        expect(taskKey("ABC", 0)).toBe("");
    });
});

describe("initials", () => {
    it.each([
        ["Mobile App", "MA"],
        ["  one  ", "O"],
        ["a b c", "AB"],
        ["ışık yolu", "IY"],
        ["", "?"],
        ["   ", "?"],
        ["😀 fun", "😀F"],
    ])("%j is %j", (name, expected) => {
        expect(initials(name)).toBe(expected);
    });
});

describe("priority", () => {
    it("lists urgent first and none last", () => {
        expect(priorities.map((p) => p.value)).toEqual(["urgent", "high", "medium", "low", "none"]);
    });
    it("looks up info and gives every priority its own icon", () => {
        expect(priorityInfo("high").label).toBe("task.priority.high");
        expect(new Set(priorities.map((p) => p.Icon)).size).toBe(priorities.length);
    });
});

describe("labelColors", () => {
    it("has a dot class for each colour", () => {
        for (const c of labelColors) expect(labelDotClass(c.value)).toBe(c.dot);
    });
    it("falls back to gray", () => {
        expect(labelDotClass("nope" as never)).toBe("bg-gray-500");
    });
});

describe("statusColors", () => {
    it("are valid #rrggbb values", () => {
        for (const color of statusColors) expect(color).toMatch(/^#[0-9a-f]{6}$/);
    });
});

describe("shortcuts", () => {
    it("has no duplicated key combination inside the global ones", () => {
        const seen = new Set<string>();
        for (const item of shortcutGroups.flatMap((g) => g.items).filter((i) => i.global)) {
            const combo = item.keys.join("+");
            expect(seen.has(combo), combo).toBe(false);
            seen.add(combo);
        }
    });
});

describe("submitOnModEnter", () => {
    function event(init: Partial<{ key: string; ctrlKey: boolean; metaKey: boolean }>) {
        const requestSubmit = vi.fn();
        const preventDefault = vi.fn();
        const e = {
            key: "Enter",
            ctrlKey: false,
            metaKey: false,
            preventDefault,
            currentTarget: { form: { requestSubmit } },
            ...init,
        } as unknown as KeyboardEvent<HTMLTextAreaElement>;
        return { e, requestSubmit, preventDefault };
    }
    it("submits on Ctrl+Enter and Cmd+Enter", () => {
        for (const init of [{ ctrlKey: true }, { metaKey: true }]) {
            const { e, requestSubmit, preventDefault } = event(init);
            submitOnModEnter(e);
            expect(requestSubmit).toHaveBeenCalledOnce();
            expect(preventDefault).toHaveBeenCalledOnce();
        }
    });
    it("leaves plain Enter and other keys alone", () => {
        for (const init of [{}, { key: "a", ctrlKey: true }]) {
            const { e, requestSubmit } = event(init);
            submitOnModEnter(e);
            expect(requestSubmit).not.toHaveBeenCalled();
        }
    });
});
