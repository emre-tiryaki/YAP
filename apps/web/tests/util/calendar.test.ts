import { describe, expect, it } from "vitest";
import {
    addDays,
    addMonths,
    calendarDays,
    firstDayIndex,
    isSameDay,
    startOfDay,
    weekDays,
} from "../../src/util/calendar";

describe("calendar", () => {
    it("knows the first day of the week", () => {
        expect(firstDayIndex("sunday")).toBe(0);
        expect(firstDayIndex("monday")).toBe(1);
    });

    it("shows 42 days starting on the week start", () => {
        // 1 Jan 2026 is a Thursday.
        const monday = calendarDays(new Date(2026, 0, 15), "monday");
        expect(monday).toHaveLength(42);
        expect(monday[0]).toEqual(new Date(2025, 11, 29));
        const sunday = calendarDays(new Date(2026, 0, 15), "sunday");
        expect(sunday[0]).toEqual(new Date(2025, 11, 28));
    });

    it("starts at the 1st when it is the week start", () => {
        // 1 Jun 2026 is a Monday.
        expect(calendarDays(new Date(2026, 5, 20), "monday")[0]).toEqual(new Date(2026, 5, 1));
    });

    it("adds days across month ends and months to the 1st", () => {
        expect(addDays(new Date(2026, 0, 31), 1)).toEqual(new Date(2026, 1, 1));
        expect(addMonths(new Date(2026, 0, 31), 1)).toEqual(new Date(2026, 1, 1));
        expect(addMonths(new Date(2026, 0, 15), -1)).toEqual(new Date(2025, 11, 1));
    });

    it("strips the time and compares days", () => {
        expect(startOfDay(new Date(2026, 3, 5, 17, 30))).toEqual(new Date(2026, 3, 5));
        expect(isSameDay(new Date(2026, 3, 5, 1), new Date(2026, 3, 5, 23))).toBe(true);
        expect(isSameDay(new Date(2026, 3, 5), new Date(2026, 3, 6))).toBe(false);
    });

    it("returns the 7 days of a week", () => {
        const week = weekDays(new Date(2026, 5, 17), "monday"); // Wednesday
        expect(week).toHaveLength(7);
        expect(week[0]).toEqual(new Date(2026, 5, 15));
        expect(week[6]).toEqual(new Date(2026, 5, 21));
    });
});
