import { describe, expect, it } from "vitest";
import {
    daysFromToday,
    formatDate,
    formatRelativeTime,
    fromDateInputValue,
    isWithinLastMinute,
    toDateInputValue,
} from "../../src/util/date";

describe("date input values", () => {
    it("round-trips a local day", () => {
        const date = new Date(2026, 2, 5);
        expect(toDateInputValue(date)).toBe("2026-03-05");
        expect(fromDateInputValue("2026-03-05")).toEqual(date);
    });

    it("maps empty to null and null to empty", () => {
        expect(toDateInputValue(null)).toBe("");
        expect(fromDateInputValue("")).toBeNull();
    });
});

describe("daysFromToday", () => {
    const now = new Date(2026, 5, 15, 23, 59);

    it.each([
        [new Date(2026, 5, 15, 0, 0), 0],
        [new Date(2026, 5, 16, 12, 0), 1],
        [new Date(2026, 5, 14, 23, 59), -1],
        [new Date(2026, 5, 22), 7],
    ])("%s is %i days away", (date, expected) => {
        expect(daysFromToday(date, now)).toBe(expected);
    });
});

describe("formatRelativeTime", () => {
    const now = new Date("2026-06-15T12:00:00Z");

    it("is null under a minute and from a week on", () => {
        expect(formatRelativeTime(new Date(now.getTime() - 59_000), "en", now)).toBeNull();
        expect(formatRelativeTime(new Date(now.getTime() - 7 * 86_400_000), "en", now)).toBeNull();
    });

    it("uses minutes and hours", () => {
        expect(formatRelativeTime(new Date(now.getTime() - 5 * 60_000), "en", now)).toBe("5 minutes ago");
        expect(formatRelativeTime(new Date(now.getTime() - 3 * 3_600_000), "en", now)).toBe("3 hours ago");
    });

    it("works for the future too", () => {
        expect(formatRelativeTime(new Date(now.getTime() + 2 * 60_000), "en", now)).toBe("in 2 minutes");
    });
});

describe("isWithinLastMinute", () => {
    const now = new Date("2026-06-15T12:00:00Z");
    it("checks the absolute distance", () => {
        expect(isWithinLastMinute(new Date(now.getTime() - 59_999), now)).toBe(true);
        expect(isWithinLastMinute(new Date(now.getTime() - 60_000), now)).toBe(false);
    });
});

describe("formatDate", () => {
    const date = new Date(2026, 0, 9);
    it.each([
        ["dmy", "09.01.2026"],
        ["mdy", "01/09/2026"],
        ["iso", "2026-01-09"],
    ] as const)("%s", (format, expected) => {
        expect(formatDate(date, format)).toBe(expected);
    });
});
