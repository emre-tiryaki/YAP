import { screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import en from "../../src/i18n/en.json";
import { makeTask } from "../support/fixtures";
import { renderWithProviders } from "../support/render";
import type { Task } from "../../src/types/task";
import { MiniCalendar } from "../../src/components/MiniCalendar";

beforeEach(() => vi.useFakeTimers({ toFake: ["Date"] }).setSystemTime(new Date(2026, 5, 15, 12)));
afterEach(() => vi.useRealTimers());

const task = (day: number): Task => ({
    ...makeTask({ id: `t${day}`, dueDate: new Date(2026, 5, day) }),
    projectId: "p",
    projectName: "P",
    planId: "pl",
});

describe("MiniCalendar", () => {
    function cells() {
        const region = screen.getByRole("region", { name: en["home.calendar"] });
        return within(region);
    }

    it("shows the current month and week days starting Monday", () => {
        renderWithProviders(<MiniCalendar tasks={[]} />);
        expect(cells().getByRole("heading")).toHaveTextContent("June 2026");
        expect(cells().getAllByText(/^1$/).length).toBeGreaterThan(0);
    });

    it("marks days that have tasks due with a count in the title", () => {
        renderWithProviders(<MiniCalendar tasks={[task(10), task(10), task(20)]} />);
        const busy = cells().getAllByTitle(/^2 /);
        expect(busy).toHaveLength(1);
        expect(busy[0]).toHaveTextContent("10");
        expect(cells().getAllByTitle(/^1 /)).toHaveLength(1);
    });

    it("moves between months and back to today", async () => {
        const { user } = renderWithProviders(<MiniCalendar tasks={[]} />);
        await user.click(cells().getByRole("button", { name: en["calendar.next"] }));
        expect(cells().getByRole("heading")).toHaveTextContent("July 2026");
        await user.click(cells().getByRole("button", { name: en["calendar.prev"] }));
        await user.click(cells().getByRole("button", { name: en["calendar.prev"] }));
        expect(cells().getByRole("heading")).toHaveTextContent("May 2026");
        await user.click(cells().getByRole("button", { name: en["calendar.today"] }));
        expect(cells().getByRole("heading")).toHaveTextContent("June 2026");
    });
});
