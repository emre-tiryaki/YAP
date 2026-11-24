import type { Resource } from "../../src/types/resource";
import type { Status } from "../../src/types/status";
import type { PlanTask } from "../../src/types/task";

export function makeTask(overrides: Partial<PlanTask> = {}): PlanTask {
    return {
        id: "t1",
        title: "Task",
        description: "",
        statusId: "s1",
        statusCategory: "todo",
        position: "a0",
        dueDate: null,
        startDate: null,
        priority: "none",
        number: 1,
        labelIds: [],
        completedAt: null,
        subtaskCount: 0,
        doneSubtaskCount: 0,
        commentCount: 0,
        blocked: false,
        createdAt: new Date("2026-01-01T00:00:00Z"),
        updatedAt: new Date("2026-01-01T00:00:00Z"),
        ...overrides,
    };
}

export function makeStatus(overrides: Partial<Status> = {}): Status {
    return {
        id: "s1",
        title: "Todo",
        description: "",
        color: "#9ca3af",
        category: "todo",
        position: "a0",
        ...overrides,
    };
}

export function makeResource(overrides: Partial<Resource> = {}): Resource {
    return {
        id: "r1",
        parentId: null,
        kind: "file",
        name: "file.txt",
        mimeType: "text/plain",
        size: 10,
        isText: true,
        revision: 1,
        createdAt: new Date("2026-01-01T00:00:00Z"),
        updatedAt: new Date("2026-01-01T00:00:00Z"),
        trashedAt: null,
        trashedRootId: null,
        isRepository: false,
        ...overrides,
    };
}
