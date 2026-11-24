import { DndContext, PointerSensor, useSensor, useSensors } from "@dnd-kit/core";
import { screen, within } from "@testing-library/react";
import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import en from "../../src/i18n/en.json";
import { makeStatus, makeTask } from "../support/fixtures";
import { mockFetch } from "../support/fetch";
import { renderWithProviders } from "../support/render";
import type { TaskFilters } from "../../src/types/taskView";
import { allTaskProperties } from "../../src/util/taskView";
import { emptyFilters, groupTasks } from "../../src/util/taskFilter";
import NotFoundPage from "../../src/pages/NotFoundPage";
import { FilterBar } from "../../src/components/FilterBar";
import { ListLayout } from "../../src/components/ListLayout";

describe("FilterBar", () => {
    const statuses = [makeStatus({ id: "s1", title: "Doing" })];
    const labels = [{ id: "l1", projectId: "p", name: "Bug", color: "red" as const, position: "a" }];

    it("renders nothing without active filters", () => {
        const { container } = renderWithProviders(<FilterBar filters={emptyFilters} onChange={() => {}} />);
        expect(container).toBeEmptyDOMElement();
    });

    it("shows one pill per active filter with readable names", () => {
        const filters: TaskFilters = { status: ["s1"], priority: ["urgent", "low"], labels: ["l1", "gone"], due: "overdue", done: "open" };
        renderWithProviders(<FilterBar filters={filters} onChange={() => {}} statuses={statuses} labels={labels} />);
        expect(screen.getByText(`${en["filter.status"]}: Doing`)).toBeInTheDocument();
        expect(screen.getByText(`${en["filter.priority"]}: ${en["task.priority.urgent"]}, ${en["task.priority.low"]}`)).toBeInTheDocument();
        // An unknown label id falls back to the id itself.
        expect(screen.getByText(`${en["filter.labels"]}: Bug, gone`)).toBeInTheDocument();
        expect(screen.getByText(`${en["filter.due"]}: ${en["filter.due.overdue"]}`)).toBeInTheDocument();
        expect(screen.getByText(`${en["filter.done"]}: ${en["filter.done.open"]}`)).toBeInTheDocument();
    });

    it("removes a single filter and clears all", async () => {
        const onChange = vi.fn();
        const filters: TaskFilters = { ...emptyFilters, priority: ["high"], due: "today" };
        const { user } = renderWithProviders(<FilterBar filters={filters} onChange={onChange} />);
        await user.click(screen.getByRole("button", { name: new RegExp(`${en["filter.remove"]}: ${en["filter.due"]}`) }));
        expect(onChange).toHaveBeenLastCalledWith({ ...filters, due: null });
        await user.click(screen.getByRole("button", { name: en["filter.clear"] }));
        expect(onChange).toHaveBeenLastCalledWith(emptyFilters);
    });
});

// Same constraint as the real board: a click is not a drag.
function Dnd({ children }: { children: ReactNode }) {
    const sensors = useSensors(useSensor(PointerSensor, { activationConstraint: { distance: 5 } }));
    return <DndContext sensors={sensors}>{children}</DndContext>;
}

describe("ListLayout", () => {
    beforeEach(() => mockFetch({ body: [] }));

    const todo = makeStatus({ id: "s1", title: "Todo" });
    const doing = makeStatus({ id: "s2", title: "Doing", category: "in_progress" });
    const tasks = [
        makeTask({ id: "a", title: "Write docs", statusId: "s1" }),
        makeTask({ id: "b", title: "Ship it", statusId: "s2", statusCategory: "in_progress" }),
        makeTask({ id: "c", title: "Fix bug", statusId: "s1" }),
    ];
    const context = {
        statuses: [todo, doing],
        labels: [],
        names: {
            all: "All",
            noLabel: "No label",
            priority: { urgent: "U", high: "H", medium: "M", low: "L", none: "N" },
            due: { overdue: "O", today: "T", week: "W", later: "L", none: "-" },
        },
    };

    function setup(overrides: Partial<Parameters<typeof ListLayout>[0]> = {}) {
        const groups = groupTasks(tasks, { groupBy: "status", showEmptyGroups: true }, context);
        const props = {
            projectId: "p1",
            planId: "pl1",
            statuses: [todo, doing],
            groups,
            plain: true,
            hiddenByGroup: {},
            visible: allTaskProperties,
            canAddStatus: true,
            activeTaskId: null,
            onTaskAction: vi.fn(),
            onOpenTask: vi.fn(),
            onCreateStatus: vi.fn(),
            ...overrides,
        };
        const view = renderWithProviders(
            <Dnd>
                <ListLayout {...props} />
            </Dnd>,
        );
        return { props, ...view };
    }

    it("renders a section per group with its tasks and count", () => {
        setup();
        const todoSection = screen.getByRole("region", { name: "Todo" });
        expect(within(todoSection).getByText("Write docs")).toBeInTheDocument();
        expect(within(todoSection).getByText("Fix bug")).toBeInTheDocument();
        expect(within(todoSection).getByText("2")).toBeInTheDocument();
        const doingSection = screen.getByRole("region", { name: "Doing" });
        expect(within(doingSection).getByText("Ship it")).toBeInTheDocument();
    });

    it("collapses a group and remembers it", async () => {
        const { user } = setup();
        const toggle = screen.getByRole("button", { name: `${en["plan.group.collapse"]}: Todo` });
        expect(toggle).toHaveAttribute("aria-expanded", "true");
        await user.click(toggle);
        expect(screen.queryByText("Write docs")).not.toBeInTheDocument();
        expect(screen.getByRole("button", { name: `${en["plan.group.expand"]}: Todo` })).toHaveAttribute("aria-expanded", "false");
        expect(screen.getByText("Ship it")).toBeInTheDocument();
        // The collapsed state lives in a module-level store; leave it as found.
        await user.click(screen.getByRole("button", { name: `${en["plan.group.expand"]}: Todo` }));
        expect(screen.getByText("Write docs")).toBeInTheDocument();
    });

    it("opens a task when its row is clicked", async () => {
        const { user, props } = setup();
        await user.click(screen.getByText("Ship it"));
        expect(props.onOpenTask).toHaveBeenCalledWith(expect.objectContaining({ id: "b" }));
    });

    it("offers adding a status only when allowed", async () => {
        const { user, props } = setup();
        await user.click(screen.getByRole("button", { name: en["plan.status.add"] }));
        expect(props.onCreateStatus).toHaveBeenCalledOnce();
    });

    it("hides the add-status row when not allowed", () => {
        setup({ canAddStatus: false });
        expect(screen.queryByRole("button", { name: en["plan.status.add"] })).not.toBeInTheDocument();
    });
});

describe("NotFoundPage", () => {
    it("explains and links home", () => {
        renderWithProviders(<NotFoundPage />);
        expect(screen.getByText("404")).toBeInTheDocument();
        expect(screen.getByRole("link", { name: en["error.goHome"] })).toHaveAttribute("href", "/home");
    });
});
