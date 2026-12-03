import type {
    Device,
    Invitation,
    LoginResult,
    ServerInfo,
    SyncState,
    SyncStatus,
} from "../types/server";
import type { ImportCounts, ImportResult } from "../types/account";
import type {
    AiAttachment,
    AiAttachmentKind,
    AiAttachmentStatus,
    AiChat,
    AiChatDetail,
    AiConnection,
    AiMessage,
    AiMessageStatus,
    AiPreset,
    AiProvider,
    AiSendInput,
    AiSendResult,
    AiStreamHandlers,
    CreateAiConnectionInput,
    TestAiConnectionInput,
    UpdateAiConnectionInput,
} from "../types/ai";
import type { Comment } from "../types/comment";
import type {
    RelationKind,
    RelationView,
    TaskEvent,
    TaskEventAction,
    TaskRelation,
} from "../types/taskActivity";
import type { RecentComment } from "../types/notification";
import type { SearchResults } from "../types/search";
import type {
    CreateLabelInput,
    Label,
    LabelColor,
    UpdateLabelInput,
} from "../types/label";
import type { AccessList } from "../types/access";
import type { Member } from "../types/member";
import type { Role, UpdateRoleInput } from "../types/role";
import type { Team, TeamMember, TeamRole } from "../types/team";
import type { CreatePlanInput, Plan, UpdatePlanInput } from "../types/plan";
import type {
    CreateProjectInput,
    Project,
    UpdateProjectInput,
} from "../types/project";
import type {
    CreateStatusInput,
    Status,
    UpdateStatusInput,
} from "../types/status";
import type {
    CreateTaskInput,
    MoveTaskInput,
    PlanTask,
    StatusCategory,
    Subtask,
    Task,
    TaskPriority,
    UpdateTaskInput,
} from "../types/task";
import type {
    UpdateWorkspaceInput,
    Workspace,
    WorkspaceSummary,
} from "../types/workspace";
import type {
    AddRepositoryInput,
    CheckoutError,
    CheckoutState,
    ConnectResult,
    ConnectState,
    DeviceFlow,
    GitHubAccount,
    GitHubRepo,
    GitHubStatus,
    CloneRepositoryInput,
    LocalFolder,
    RepoEntry,
    Repository,
    RepositoryClone,
    RepoCommit,
} from "../types/github";
import type {
    LinkedTask,
    OnConflict,
    Resource,
    ResourceAction,
    ResourceEvent,
    ResourceEventScope,
    ResourceKind,
} from "../types/resource";
import type {
    Reminder,
    UpdateUserSettingsInput,
    UserSettings,
} from "../types/userSettings";

type WorkspaceDto = {
    id: string;
    name: string;
    user_name: string;
};

type SearchResultsDto = {
    projects: { id: string; name: string; icon: string }[];
    plans: {
        id: string;
        project_id: string;
        project_name: string;
        name: string;
        icon: string;
    }[];
    tasks: {
        id: string;
        project_id: string;
        project_name: string;
        plan_id: string;
        plan_name: string;
        parent_id: string | null;
        title: string;
        done: boolean;
    }[];
    resources: {
        id: string;
        parent_id: string | null;
        parent_name: string | null;
        kind: ResourceKind;
        name: string;
        mime_type: string;
        is_text: boolean;
    }[];
};

type ProjectDto = {
    id: string;
    name: string;
    description: string;
    icon: string;
    identifier: string;
    restricted: boolean;
    task_count: number;
    done_task_count: number;
};

type TaskDto = {
    id: string;
    title: string;
    description: string;
    project_id: string;
    project_name: string;
    plan_id: string;
    status_id: string;
    position: string;
    due_date: string | null;
    start_date: string | null;
    blocked: boolean;
    priority: TaskPriority;
    number: number;
    label_ids?: string[];
    status_category: StatusCategory;
    completed_at: string | null;
    created_at: string;
    updated_at: string;
};

type PlanDto = {
    id: string;
    project_id: string;
    team_id: string | null;
    team_name: string | null;
    name: string;
    description: string;
    icon: string;
    restricted: boolean;
    task_count: number;
    done_task_count: number;
};

type StatusDto = {
    id: string;
    plan_id: string;
    title: string;
    description: string;
    color: string;
    category: StatusCategory;
    position: string;
};

type PlanTaskDto = {
    id: string;
    title: string;
    description: string;
    status_id: string;
    status_category: StatusCategory;
    position: string;
    due_date: string | null;
    start_date: string | null;
    blocked: boolean;
    priority: TaskPriority;
    number: number;
    label_ids?: string[];
    completed_at: string | null;
    // Sent for plan tasks; the upcoming list leaves them out.
    subtask_count?: number;
    done_subtask_count?: number;
    comment_count?: number;
    created_at: string;
    updated_at: string;
};

type SubtaskDto = {
    id: string;
    parent_id: string;
    title: string;
    plan_id: string;
    status_id: string;
    status_category: StatusCategory;
    completed_at: string | null;
};

type CommentDto = {
    id: string;
    task_id: string;
    author_id: string;
    author_name: string;
    body: string;
    created_at: string;
    updated_at: string;
    is_own: boolean;
};

type ResourceDto = {
    id: string;
    parent_id: string | null;
    kind: ResourceKind;
    name: string;
    mime_type: string;
    size: number;
    is_text: boolean;
    revision: number;
    created_at: string;
    updated_at: string;
    trashed_at: string | null;
    trashed_root_id: string | null;
    is_repository: boolean;
};

type ResourceEventDto = {
    id: string;
    resource_id: string;
    resource_kind: ResourceKind;
    actor_id: string;
    actor_name: string;
    action: ResourceAction;
    task_id: string | null;
    details: {
        name?: string;
        from?: string;
        to?: string;
        size?: number;
        replaced?: boolean;
        task_title?: string;
    };
    created_at: string;
    updated_at: string;
};

type LinkedTaskDto = {
    id: string;
    title: string;
    project_id: string;
    project_name: string;
    plan_id: string;
    completed_at: string | null;
};

type UserSettingsDto = {
    autosave_enabled: boolean;
    autosave_delay_ms: number;
    hide_done: boolean;
    done_to_bottom: boolean;
    status_names: { todo: string; in_progress: string; done: string };
    notifications: {
        due_soon: boolean;
        reminder: Reminder;
        overdue: boolean;
        comments: boolean;
        sound: boolean;
    };
    repositories_auto_update: boolean;
    ai_instructions: string;
};

type UpdateUserSettingsDto = Partial<
    Omit<UserSettingsDto, "status_names" | "notifications">
> & {
    status_names?: Partial<UserSettingsDto["status_names"]>;
    notifications?: Partial<UserSettingsDto["notifications"]>;
};

type RecentCommentDto = {
    id: string;
    task_id: string;
    task_title: string;
    project_id: string;
    plan_id: string;
    parent_id: string;
    author_name: string;
    body: string;
    created_at: string;
};

export class ApiError extends Error {
    status: number;
    // The whole error body, for extra fields such as `backup_path`.
    body: Record<string, unknown>;

    constructor(status: number, message: string, body: Record<string, unknown> = {}) {
        super(message);
        this.status = status;
        this.body = body;
    }
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
    return send<T>(path, {
        ...init,
        headers: { "Content-Type": "application/json" },
    });
}

async function send<T>(path: string, init: RequestInit): Promise<T> {
    const response = await fetch(path, init);

    if (!response.ok) {
        const body: unknown = await response.json().catch(() => null);
        const code =
            typeof body === "object" &&
            body !== null &&
            "error" in body &&
            typeof body.error === "string"
                ? body.error
                : "unknown";
        throw new ApiError(
            response.status,
            code,
            typeof body === "object" && body !== null ? (body as Record<string, unknown>) : {},
        );
    }

    if (response.status === 204) return undefined as T;
    return (await response.json()) as T;
}

function toProject(dto: ProjectDto): Project {
    return {
        id: dto.id,
        name: dto.name,
        description: dto.description,
        icon: dto.icon,
        identifier: dto.identifier,
        restricted: dto.restricted ?? false,
        taskCount: dto.task_count,
        doneTaskCount: dto.done_task_count ?? 0,
    };
}

function toTask(dto: TaskDto): Task {
    return {
        ...toPlanTask(dto),
        projectId: dto.project_id,
        projectName: dto.project_name,
        planId: dto.plan_id,
    };
}

function toPlan(dto: PlanDto): Plan {
    return {
        id: dto.id,
        projectId: dto.project_id,
        name: dto.name,
        description: dto.description,
        icon: dto.icon,
        teamName: dto.team_name,
        restricted: dto.restricted ?? false,
        taskCount: dto.task_count,
        doneTaskCount: dto.done_task_count,
    };
}

function toStatus(dto: StatusDto): Status {
    return {
        id: dto.id,
        title: dto.title,
        description: dto.description,
        color: dto.color,
        category: dto.category,
        position: dto.position,
    };
}

function toPlanTask(dto: PlanTaskDto): PlanTask {
    return {
        id: dto.id,
        title: dto.title,
        description: dto.description,
        statusId: dto.status_id,
        statusCategory: dto.status_category,
        position: dto.position,
        dueDate: dto.due_date ? new Date(dto.due_date) : null,
        startDate: dto.start_date ? new Date(dto.start_date) : null,
        blocked: dto.blocked,
        priority: dto.priority,
        number: dto.number,
        labelIds: dto.label_ids ?? [],
        completedAt: dto.completed_at ? new Date(dto.completed_at) : null,
        subtaskCount: dto.subtask_count ?? 0,
        doneSubtaskCount: dto.done_subtask_count ?? 0,
        commentCount: dto.comment_count ?? 0,
        createdAt: new Date(dto.created_at),
        updatedAt: new Date(dto.updated_at),
    };
}

function toSubtask(dto: SubtaskDto): Subtask {
    return {
        id: dto.id,
        parentId: dto.parent_id,
        title: dto.title,
        planId: dto.plan_id,
        statusId: dto.status_id,
        statusCategory: dto.status_category,
        completedAt: dto.completed_at ? new Date(dto.completed_at) : null,
    };
}

function toComment(dto: CommentDto): Comment {
    return {
        id: dto.id,
        taskId: dto.task_id,
        authorId: dto.author_id,
        authorName: dto.author_name,
        body: dto.body,
        createdAt: new Date(dto.created_at),
        updatedAt: new Date(dto.updated_at),
        isOwn: dto.is_own,
    };
}

type WorkspaceSummaryDto = {
    id: string;
    name: string;
    kind: "personal" | "team";
    membership_id: string;
    role_id: string;
    role_key: string;
    role_name: string;
    permissions: string[];
};

export async function listWorkspaces(): Promise<WorkspaceSummary[]> {
    const dtos = await request<WorkspaceSummaryDto[]>("/api/workspaces");
    return dtos.map((d) => ({
        id: d.id,
        name: d.name,
        kind: d.kind,
        membershipId: d.membership_id,
        roleId: d.role_id,
        roleKey: d.role_key,
        roleName: d.role_name,
        permissions: d.permissions,
    }));
}

export async function getWorkspace(workspaceId: string): Promise<Workspace> {
    const dto = await request<WorkspaceDto>(`/api/w/${workspaceId}/workspace`);
    return { id: dto.id, name: dto.name, username: dto.user_name };
}

export async function search(
    workspaceId: string,
    query: string,
    signal?: AbortSignal,
): Promise<SearchResults> {
    const params = new URLSearchParams({ q: query });
    const dto = await request<SearchResultsDto>(`/api/w/${workspaceId}/search?${params}`, {
        signal,
    });
    return {
        projects: dto.projects.map((p) => ({
            id: p.id,
            name: p.name,
            icon: p.icon,
        })),
        plans: dto.plans.map((p) => ({
            id: p.id,
            projectId: p.project_id,
            projectName: p.project_name,
            name: p.name,
            icon: p.icon,
        })),
        tasks: dto.tasks.map((t) => ({
            id: t.id,
            projectId: t.project_id,
            projectName: t.project_name,
            planId: t.plan_id,
            planName: t.plan_name,
            parentId: t.parent_id,
            title: t.title,
            done: t.done,
        })),
        resources: dto.resources.map((r) => ({
            id: r.id,
            parentId: r.parent_id,
            parentName: r.parent_name,
            kind: r.kind,
            name: r.name,
            mimeType: r.mime_type,
            isText: r.is_text,
        })),
    };
}

export async function listProjects(workspaceId: string): Promise<Project[]> {
    const dtos = await request<ProjectDto[]>(`/api/w/${workspaceId}/projects`);
    return dtos.map(toProject);
}

export async function createProject(
    workspaceId: string,
    input: CreateProjectInput,
): Promise<Project> {
    const dto = await request<ProjectDto>(`/api/w/${workspaceId}/projects`, {
        method: "POST",
        body: JSON.stringify({ ...input, access: input.access && toAccessDto(input.access) }),
    });
    return toProject(dto);
}

export async function getProject(workspaceId: string, projectId: string): Promise<Project> {
    const dto = await request<ProjectDto>(`/api/w/${workspaceId}/projects/${projectId}`)
    return toProject(dto)
}

export async function listPlans(workspaceId: string, projectId: string): Promise<Plan[]> {
    const dtos = await request<PlanDto[]>(`/api/w/${workspaceId}/projects/${projectId}/plans`)
    return dtos.map(toPlan)
}

export async function createPlan(
    workspaceId: string,
    projectId: string,
    input: CreatePlanInput,
): Promise<Plan> {
    const dto = await request<PlanDto>(`/api/w/${workspaceId}/projects/${projectId}/plans`, {
        method: "POST",
        body: JSON.stringify({ ...input, access: input.access && toAccessDto(input.access) }),
    });
    return toPlan(dto);
}

export async function listUpcomingTasks(workspaceId: string): Promise<Task[]> {
    const dtos = await request<TaskDto[]>(`/api/w/${workspaceId}/tasks/upcoming`);
    return dtos.map(toTask);
}

export async function createTask(
    workspaceId: string,
    projectId: string,
    input: CreateTaskInput,
): Promise<Task> {
    const dto = await request<TaskDto>(`/api/w/${workspaceId}/projects/${projectId}/tasks`, {
        method: "POST",
        body: JSON.stringify({
            title: input.title,
            description: input.description ?? "",
            due_date: input.dueDate ? input.dueDate.toISOString() : null,
            start_date: input.startDate ? input.startDate.toISOString() : null,
            priority: input.priority ?? "none",
            plan_id: input.planId ?? "",
            status_id: input.statusId ?? "",
        }),
    });
    return toTask(dto);
}

function planPath(workspaceId: string, projectId: string, planId: string): string {
    return `/api/w/${workspaceId}/projects/${projectId}/plans/${planId}`;
}

export async function getPlan(workspaceId: string, projectId: string, planId: string): Promise<Plan> {
    const dto = await request<PlanDto>(planPath(workspaceId, projectId, planId));
    return toPlan(dto);
}

export async function listStatuses(
    workspaceId: string,
    projectId: string,
    planId: string,
): Promise<Status[]> {
    const dtos = await request<StatusDto[]>(
        `${planPath(workspaceId, projectId, planId)}/statuses`,
    );
    return dtos.map(toStatus);
}

export async function createStatus(
    workspaceId: string,
    projectId: string,
    planId: string,
    input: CreateStatusInput,
): Promise<Status> {
    const dto = await request<StatusDto>(
        `${planPath(workspaceId, projectId, planId)}/statuses`,
        { method: "POST", body: JSON.stringify(input) },
    );
    return toStatus(dto);
}

export async function updateStatus(
    workspaceId: string,
    projectId: string,
    planId: string,
    statusId: string,
    input: UpdateStatusInput,
): Promise<Status> {
    const dto = await request<StatusDto>(
        `${planPath(workspaceId, projectId, planId)}/statuses/${statusId}`,
        { method: "PATCH", body: JSON.stringify(input) },
    );
    return toStatus(dto);
}

// Deletes the status together with the tasks in it.
export async function deleteStatus(
    workspaceId: string,
    projectId: string,
    planId: string,
    statusId: string,
): Promise<void> {
    await request<void>(`${planPath(workspaceId, projectId, planId)}/statuses/${statusId}`, {
        method: "DELETE",
    });
}

// Places the status at `index` among the other statuses of its plan.
export async function moveStatus(
    workspaceId: string,
    projectId: string,
    planId: string,
    statusId: string,
    index: number,
): Promise<void> {
    await request<void>(
        `${planPath(workspaceId, projectId, planId)}/statuses/${statusId}/move`,
        { method: "POST", body: JSON.stringify({ index }) },
    );
}

export async function listPlanTasks(
    workspaceId: string,
    projectId: string,
    planId: string,
): Promise<PlanTask[]> {
    const dtos = await request<PlanTaskDto[]>(
        `${planPath(workspaceId, projectId, planId)}/tasks`,
    );
    return dtos.map(toPlanTask);
}

export async function moveTask(
    workspaceId: string,
    taskId: string,
    input: MoveTaskInput,
): Promise<void> {
    await request<void>(`/api/w/${workspaceId}/tasks/${taskId}/move`, {
        method: "POST",
        body: JSON.stringify({ status_id: input.statusId, index: input.index }),
    });
}

export async function deleteTask(workspaceId: string, taskId: string): Promise<void> {
    await request<void>(`/api/w/${workspaceId}/tasks/${taskId}`, { method: "DELETE" });
}

export async function updateProject(
    workspaceId: string,
    projectId: string,
    input: UpdateProjectInput,
): Promise<Project> {
    const dto = await request<ProjectDto>(`/api/w/${workspaceId}/projects/${projectId}`, {
        method: "PATCH",
        body: JSON.stringify(input),
    });
    return toProject(dto);
}

export async function deleteProject(workspaceId: string, projectId: string): Promise<void> {
    await request<void>(`/api/w/${workspaceId}/projects/${projectId}`, { method: "DELETE" });
}

export async function updatePlan(
    workspaceId: string,
    projectId: string,
    planId: string,
    input: UpdatePlanInput,
): Promise<Plan> {
    const dto = await request<PlanDto>(planPath(workspaceId, projectId, planId), {
        method: "PATCH",
        body: JSON.stringify(input),
    });
    return toPlan(dto);
}

export async function deletePlan(
    workspaceId: string,
    projectId: string,
    planId: string,
): Promise<void> {
    await request<void>(planPath(workspaceId, projectId, planId), { method: "DELETE" });
}

// Only the fields present in `input` are sent; a null due date clears it.
export async function updateTask(
    workspaceId: string,
    taskId: string,
    input: UpdateTaskInput,
): Promise<PlanTask> {
    const body: Record<string, string | string[] | null> = {};
    if (input.title !== undefined) body.title = input.title;
    if (input.description !== undefined) body.description = input.description;
    if (input.dueDate !== undefined)
        body.due_date = input.dueDate ? input.dueDate.toISOString() : null;
    if (input.startDate !== undefined)
        body.start_date = input.startDate ? input.startDate.toISOString() : null;
    if (input.priority !== undefined) body.priority = input.priority;
    if (input.labelIds !== undefined) body.label_ids = input.labelIds;
    const dto = await request<PlanTaskDto>(`/api/w/${workspaceId}/tasks/${taskId}`, {
        method: "PATCH",
        body: JSON.stringify(body),
    });
    return toPlanTask(dto);
}

type TaskEventDto = {
    id: string;
    actor_id: string;
    action: TaskEventAction;
    details: Record<string, string>;
    created_at: string;
};

export async function listTaskActivity(workspaceId: string, taskId: string): Promise<TaskEvent[]> {
    const dtos = await request<TaskEventDto[]>(`/api/w/${workspaceId}/tasks/${taskId}/activity`);
    return dtos.map((dto) => ({
        id: dto.id,
        action: dto.action,
        details: dto.details,
        createdAt: new Date(dto.created_at),
    }));
}

type TaskRelationDto = {
    view: RelationView;
    task_id: string;
    title: string;
    number: number;
    project_id: string;
    plan_id: string;
    completed_at: string | null;
};

export async function listTaskRelations(workspaceId: string, taskId: string): Promise<TaskRelation[]> {
    const dtos = await request<TaskRelationDto[]>(`/api/w/${workspaceId}/tasks/${taskId}/relations`);
    return dtos.map((dto) => ({
        view: dto.view,
        taskId: dto.task_id,
        title: dto.title,
        number: dto.number,
        projectId: dto.project_id,
        planId: dto.plan_id,
        completedAt: dto.completed_at ? new Date(dto.completed_at) : null,
    }));
}

// `taskId` blocks, relates to or duplicates `relatedTaskId`.
export async function addTaskRelation(
    workspaceId: string,
    taskId: string,
    relatedTaskId: string,
    kind: RelationKind,
): Promise<void> {
    await request<void>(`/api/w/${workspaceId}/tasks/${taskId}/relations`, {
        method: "POST",
        body: JSON.stringify({ related_task_id: relatedTaskId, kind }),
    });
}

export async function removeTaskRelation(
    workspaceId: string,
    taskId: string,
    relatedTaskId: string,
): Promise<void> {
    await request<void>(`/api/w/${workspaceId}/tasks/${taskId}/relations/${relatedTaskId}`, {
        method: "DELETE",
    });
}

export async function listSubtasks(workspaceId: string, taskId: string): Promise<Subtask[]> {
    const dtos = await request<SubtaskDto[]>(`/api/w/${workspaceId}/tasks/${taskId}/subtasks`);
    return dtos.map(toSubtask);
}

export async function createSubtask(
    workspaceId: string,
    parentId: string,
    title: string,
): Promise<Subtask> {
    const dto = await request<SubtaskDto>(`/api/w/${workspaceId}/tasks/${parentId}/subtasks`, {
        method: "POST",
        body: JSON.stringify({ title }),
    });
    return toSubtask(dto);
}

// Marks the task finished or reopens it. Its status and position are kept.
export async function setTaskDone(
    workspaceId: string,
    taskId: string,
    done: boolean,
): Promise<Subtask> {
    const dto = await request<SubtaskDto>(`/api/w/${workspaceId}/tasks/${taskId}/done`, {
        method: "POST",
        body: JSON.stringify({ done }),
    });
    return toSubtask(dto);
}

export async function listComments(workspaceId: string, taskId: string): Promise<Comment[]> {
    const dtos = await request<CommentDto[]>(`/api/w/${workspaceId}/tasks/${taskId}/comments`);
    return dtos.map(toComment);
}

export async function createComment(
    workspaceId: string,
    taskId: string,
    body: string,
): Promise<Comment> {
    const dto = await request<CommentDto>(`/api/w/${workspaceId}/tasks/${taskId}/comments`, {
        method: "POST",
        body: JSON.stringify({ body }),
    });
    return toComment(dto);
}

export async function updateComment(
    workspaceId: string,
    commentId: string,
    body: string,
): Promise<Comment> {
    const dto = await request<CommentDto>(`/api/w/${workspaceId}/comments/${commentId}`, {
        method: "PATCH",
        body: JSON.stringify({ body }),
    });
    return toComment(dto);
}

export async function deleteComment(workspaceId: string, commentId: string): Promise<void> {
    await request<void>(`/api/w/${workspaceId}/comments/${commentId}`, { method: "DELETE" });
}

export async function updateWorkspace(
    workspaceId: string,
    input: UpdateWorkspaceInput,
): Promise<Workspace> {
    const dto = await request<WorkspaceDto>(`/api/w/${workspaceId}/workspace`, {
        method: "PATCH",
        body: JSON.stringify({ name: input.name, user_name: input.username }),
    });
    return { id: dto.id, name: dto.name, username: dto.user_name };
}

function toResource(dto: ResourceDto): Resource {
    return {
        id: dto.id,
        parentId: dto.parent_id,
        kind: dto.kind,
        name: dto.name,
        mimeType: dto.mime_type,
        size: dto.size,
        isText: dto.is_text,
        revision: dto.revision,
        createdAt: new Date(dto.created_at),
        updatedAt: new Date(dto.updated_at),
        trashedAt: dto.trashed_at ? new Date(dto.trashed_at) : null,
        trashedRootId: dto.trashed_root_id,
        isRepository: dto.is_repository,
    };
}

function toResourceEvent(dto: ResourceEventDto): ResourceEvent {
    return {
        id: dto.id,
        resourceId: dto.resource_id,
        resourceKind: dto.resource_kind,
        actorName: dto.actor_name,
        action: dto.action,
        taskId: dto.task_id,
        details: {
            name: dto.details.name ?? "",
            from: dto.details.from,
            to: dto.details.to,
            size: dto.details.size,
            replaced: dto.details.replaced,
            taskTitle: dto.details.task_title,
        },
        createdAt: new Date(dto.created_at),
        updatedAt: new Date(dto.updated_at),
    };
}

function toLinkedTask(dto: LinkedTaskDto): LinkedTask {
    return {
        id: dto.id,
        title: dto.title,
        projectId: dto.project_id,
        projectName: dto.project_name,
        planId: dto.plan_id,
        completedAt: dto.completed_at ? new Date(dto.completed_at) : null,
    };
}

// Every live resource of the workspace; the tree is built from parentId.
export async function listResources(workspaceId: string): Promise<Resource[]> {
    const dtos = await request<ResourceDto[]>(`/api/w/${workspaceId}/resources`);
    return dtos.map(toResource);
}

export async function getResource(workspaceId: string, id: string): Promise<Resource> {
    return toResource(await request<ResourceDto>(`/api/w/${workspaceId}/resources/${id}`));
}

export async function listTrash(workspaceId: string): Promise<Resource[]> {
    const dtos = await request<ResourceDto[]>(`/api/w/${workspaceId}/resources/trash`);
    return dtos.map(toResource);
}

export async function emptyTrash(workspaceId: string): Promise<void> {
    await request<void>(`/api/w/${workspaceId}/resources/trash`, { method: "DELETE" });
}

export async function createFolder(
    workspaceId: string,
    parentId: string | null,
    name: string,
): Promise<Resource> {
    const dto = await request<ResourceDto>(`/api/w/${workspaceId}/resources/folders`, {
        method: "POST",
        body: JSON.stringify({ parent_id: parentId, name }),
    });
    return toResource(dto);
}

// Creates an empty file, ready to be edited.
export async function createFile(
    workspaceId: string,
    parentId: string | null,
    name: string,
): Promise<Resource> {
    const dto = await request<ResourceDto>(`/api/w/${workspaceId}/resources/files`, {
        method: "POST",
        body: JSON.stringify({ parent_id: parentId, name }),
    });
    return toResource(dto);
}

export async function uploadFile(
    workspaceId: string,
    parentId: string | null,
    file: File,
    onConflict: OnConflict,
    name = file.name,
): Promise<Resource> {
    const query = new URLSearchParams({ name, on_conflict: onConflict });
    if (parentId) query.set("parent_id", parentId);
    const dto = await send<ResourceDto>(`/api/w/${workspaceId}/resources/upload?${query}`, {
        method: "POST",
        headers: file.type ? { "Content-Type": file.type } : undefined,
        body: file,
    });
    return toResource(dto);
}

// URL of a file's bytes, for previews (inline) and downloads. The revision
// busts the browser cache once the content changes.
export function resourceContentUrl(
    workspaceId: string,
    resource: Pick<Resource, "id" | "revision">,
    download = false,
): string {
    const query = new URLSearchParams({ v: String(resource.revision) });
    if (download) query.set("download", "1");
    return `/api/w/${workspaceId}/resources/${resource.id}/content?${query}`;
}

export async function readResourceText(
    workspaceId: string,
    resource: Pick<Resource, "id" | "revision">,
): Promise<string> {
    const response = await fetch(resourceContentUrl(workspaceId, resource));
    if (!response.ok) {
        const body: unknown = await response.json().catch(() => null);
        const code =
            typeof body === "object" &&
            body !== null &&
            "error" in body &&
            typeof body.error === "string"
                ? body.error
                : "unknown";
        throw new ApiError(
            response.status,
            code,
            typeof body === "object" && body !== null ? (body as Record<string, unknown>) : {},
        );
    }
    return response.text();
}

// Saves the text of a file. Rejected with 409 "stale" when the file changed
// since `revision` was read.
export async function saveResourceText(
    workspaceId: string,
    id: string,
    revision: number,
    text: string,
): Promise<Resource> {
    const dto = await send<ResourceDto>(
        `/api/w/${workspaceId}/resources/${id}/content?revision=${revision}`,
        {
            method: "PUT",
            headers: { "Content-Type": "text/plain; charset=utf-8" },
            body: text,
        },
    );
    return toResource(dto);
}

export async function renameResource(
    workspaceId: string,
    id: string,
    name: string,
): Promise<Resource> {
    const dto = await request<ResourceDto>(`/api/w/${workspaceId}/resources/${id}`, {
        method: "PATCH",
        body: JSON.stringify({ name }),
    });
    return toResource(dto);
}

export async function moveResource(
    workspaceId: string,
    id: string,
    parentId: string | null,
    onConflict: OnConflict,
): Promise<Resource> {
    const dto = await request<ResourceDto>(`/api/w/${workspaceId}/resources/${id}/move`, {
        method: "POST",
        body: JSON.stringify({ parent_id: parentId, on_conflict: onConflict }),
    });
    return toResource(dto);
}

export async function copyResource(
    workspaceId: string,
    id: string,
    parentId: string | null,
    onConflict: OnConflict,
): Promise<Resource> {
    const dto = await request<ResourceDto>(`/api/w/${workspaceId}/resources/${id}/copy`, {
        method: "POST",
        body: JSON.stringify({ parent_id: parentId, on_conflict: onConflict }),
    });
    return toResource(dto);
}

export async function trashResource(workspaceId: string, id: string): Promise<void> {
    await request<void>(`/api/w/${workspaceId}/resources/${id}/trash`, { method: "POST" });
}

export async function restoreResource(workspaceId: string, id: string): Promise<Resource> {
    const dto = await request<ResourceDto>(`/api/w/${workspaceId}/resources/${id}/restore`, {
        method: "POST",
    });
    return toResource(dto);
}

// Deletes a trashed item for good.
export async function purgeResource(workspaceId: string, id: string): Promise<void> {
    await request<void>(`/api/w/${workspaceId}/resources/${id}`, { method: "DELETE" });
}

function eventsPath(workspaceId: string, scope: ResourceEventScope): string {
    switch (scope.kind) {
        case "workspace":
            return `/api/w/${workspaceId}/resources/events`;
        case "resource":
            return `/api/w/${workspaceId}/resources/${scope.id}/events`;
        case "project":
            return `/api/w/${workspaceId}/projects/${scope.id}/resource-events`;
    }
}

// A page of the activity log, newest first; `before` is the id of the oldest
// event already shown.
export async function listResourceEvents(
    workspaceId: string,
    scope: ResourceEventScope,
    before: string | null,
    limit: number,
): Promise<ResourceEvent[]> {
    const query = new URLSearchParams({ limit: String(limit) });
    if (before) query.set("before", before);
    const dtos = await request<ResourceEventDto[]>(
        `${eventsPath(workspaceId, scope)}?${query}`,
    );
    return dtos.map(toResourceEvent);
}

export async function listResourceTasks(workspaceId: string, id: string): Promise<LinkedTask[]> {
    const dtos = await request<LinkedTaskDto[]>(`/api/w/${workspaceId}/resources/${id}/tasks`);
    return dtos.map(toLinkedTask);
}

// Resources linked to a task; trashed ones included (trashedAt is set).
export async function listTaskResources(workspaceId: string, taskId: string): Promise<Resource[]> {
    const dtos = await request<ResourceDto[]>(`/api/w/${workspaceId}/tasks/${taskId}/resources`);
    return dtos.map(toResource);
}

export async function linkResource(
    workspaceId: string,
    taskId: string,
    resourceId: string,
): Promise<void> {
    await request<void>(`/api/w/${workspaceId}/tasks/${taskId}/resources/${resourceId}`, {
        method: "PUT",
    });
}

export async function unlinkResource(
    workspaceId: string,
    taskId: string,
    resourceId: string,
): Promise<void> {
    await request<void>(`/api/w/${workspaceId}/tasks/${taskId}/resources/${resourceId}`, {
        method: "DELETE",
    });
}

function toUserSettings(dto: UserSettingsDto): UserSettings {
    const n = dto.notifications;
    return {
        autosaveEnabled: dto.autosave_enabled,
        autosaveDelayMs: dto.autosave_delay_ms,
        hideDone: dto.hide_done,
        doneToBottom: dto.done_to_bottom,
        statusNames: { ...dto.status_names },
        notifications: {
            dueSoon: n.due_soon,
            reminder: n.reminder,
            overdue: n.overdue,
            comments: n.comments,
            sound: n.sound,
        },
        repositoriesAutoUpdate: dto.repositories_auto_update,
        aiInstructions: dto.ai_instructions,
    };
}

export async function getUserSettings(): Promise<UserSettings> {
    return toUserSettings(await request<UserSettingsDto>("/api/settings"));
}

export async function updateUserSettings(
    input: UpdateUserSettingsInput,
): Promise<UserSettings> {
    const body: UpdateUserSettingsDto = {};
    if (input.autosaveEnabled !== undefined)
        body.autosave_enabled = input.autosaveEnabled;
    if (input.autosaveDelayMs !== undefined)
        body.autosave_delay_ms = input.autosaveDelayMs;
    if (input.hideDone !== undefined) body.hide_done = input.hideDone;
    if (input.doneToBottom !== undefined)
        body.done_to_bottom = input.doneToBottom;
    if (input.statusNames) body.status_names = { ...input.statusNames };
    const n = input.notifications;
    if (n) {
        body.notifications = {};
        if (n.dueSoon !== undefined) body.notifications.due_soon = n.dueSoon;
        if (n.reminder !== undefined) body.notifications.reminder = n.reminder;
        if (n.overdue !== undefined) body.notifications.overdue = n.overdue;
        if (n.comments !== undefined) body.notifications.comments = n.comments;
        if (n.sound !== undefined) body.notifications.sound = n.sound;
    }
    if (input.repositoriesAutoUpdate !== undefined)
        body.repositories_auto_update = input.repositoriesAutoUpdate;
    if (input.aiInstructions !== undefined)
        body.ai_instructions = input.aiInstructions;
    const dto = await request<UserSettingsDto>("/api/settings", {
        method: "PATCH",
        body: JSON.stringify(body),
    });
    return toUserSettings(dto);
}

// Comments other members wrote at or after `since`, oldest first.
export async function listRecentComments(workspaceId: string, since: Date): Promise<RecentComment[]> {
    const params = new URLSearchParams({ since: toSecondsISO(since) });
    const dtos = await request<RecentCommentDto[]>(
        `/api/w/${workspaceId}/comments/recent?${params}`,
    );
    return dtos.map((dto) => ({
        id: dto.id,
        taskId: dto.task_id,
        taskTitle: dto.task_title,
        projectId: dto.project_id,
        planId: dto.plan_id,
        parentId: dto.parent_id || null,
        authorName: dto.author_name,
        body: dto.body,
        createdAt: new Date(dto.created_at),
    }));
}

// RFC 3339 without fractional seconds, as the backend parses it.
function toSecondsISO(date: Date): string {
    return date.toISOString().replace(/\.\d{3}Z$/, "Z");
}

// URL of the data export: a ZIP with data.json and the resource files. It is
// a plain download, so it is opened as a link instead of fetched.
export const accountExportUrl = "/api/account/export";

type ImportResultDto = {
    restored: boolean;
    added: ImportCounts;
    existing: number;
    renamed: number;
    missing_files: string[];
};

// Imports an archive made by the export. Nothing is deleted: what is still
// here is kept, the rest is added.
export async function importAccount(file: File): Promise<ImportResult> {
    const dto = await send<ImportResultDto>("/api/account/import", {
        method: "POST",
        headers: { "Content-Type": "application/zip" },
        body: file,
    });
    return {
        restored: dto.restored,
        added: dto.added,
        existing: dto.existing,
        renamed: dto.renamed,
        missingFiles: dto.missing_files,
    };
}

export type ResetAccountOptions = {
    aiChats: boolean;
    aiConnections: boolean;
};

export async function resetAccount(
    options: ResetAccountOptions = { aiChats: false, aiConnections: false },
): Promise<void> {
    await request<void>("/api/account/reset", {
        method: "POST",
        body: JSON.stringify({
            ai_chats: options.aiChats,
            ai_connections: options.aiConnections,
        }),
    });
}

type GitHubAccountDto = {
    id: number;
    login: string;
    name: string;
    avatar_url: string;
    scopes: string;
    connected_at: string;
};

type GitHubStatusDto = {
    configured: boolean;
    git_available: boolean;
    account: GitHubAccountDto | null;
};

type DeviceFlowDto = {
    user_code: string;
    verification_uri: string;
    expires_at: string;
    interval_seconds: number;
};

type GitHubRepoDto = {
    id: number;
    full_name: string;
    description: string;
    html_url: string;
    default_branch: string;
    private: boolean;
    pushed_at: string | null;
};

type RepositoryDto = {
    resource_id: string;
    github_id: number;
    full_name: string;
    html_url: string;
    branch: string;
    private: boolean;
    state: CheckoutState;
    commit_sha: string | null;
    fetched_at: string | null;
    checked_at: string | null;
    attempted_at: string | null;
    error: CheckoutError | null;
};

type RepoEntryDto = {
    name: string;
    path: string;
    kind: ResourceKind;
    size: number;
    mime_type: string;
    is_text: boolean;
    modified_at: string;
};

function optionalDate(value: string | null): Date | null {
    return value ? new Date(value) : null;
}

function toGitHubAccount(dto: GitHubAccountDto | null): GitHubAccount | null {
    if (!dto) return null;
    return {
        id: dto.id,
        login: dto.login,
        name: dto.name,
        avatarUrl: dto.avatar_url,
        scopes: dto.scopes,
        connectedAt: new Date(dto.connected_at),
    };
}

export async function getGitHubStatus(): Promise<GitHubStatus> {
    const dto = await request<GitHubStatusDto>("/api/github");
    return {
        configured: dto.configured,
        gitAvailable: dto.git_available,
        account: toGitHubAccount(dto.account),
    };
}

// Starts connecting a GitHub account with the device flow.
export async function startGitHubConnect(): Promise<DeviceFlow> {
    const dto = await request<DeviceFlowDto>("/api/github/connect", { method: "POST" });
    return {
        userCode: dto.user_code,
        verificationUri: dto.verification_uri,
        expiresAt: new Date(dto.expires_at),
        intervalSeconds: dto.interval_seconds,
    };
}

export async function pollGitHubConnect(): Promise<ConnectResult> {
    const dto = await request<{ state: ConnectState; account: GitHubAccountDto | null }>(
        "/api/github/connect/poll",
        { method: "POST" },
    );
    return { state: dto.state, account: toGitHubAccount(dto.account) };
}

export async function disconnectGitHub(): Promise<void> {
    await request<void>("/api/github/account", { method: "DELETE" });
}

export async function listGitHubRepos(): Promise<GitHubRepo[]> {
    const dtos = await request<GitHubRepoDto[]>("/api/github/repos");
    return dtos.map((dto) => ({
        id: dto.id,
        fullName: dto.full_name,
        description: dto.description,
        htmlUrl: dto.html_url,
        defaultBranch: dto.default_branch,
        private: dto.private,
        pushedAt: optionalDate(dto.pushed_at),
    }));
}

// Adds a repository to the resource tree as a read-only folder; its files
// are fetched in the background.
export async function addRepository(workspaceId: string, input: AddRepositoryInput): Promise<Resource> {
    const dto = await request<ResourceDto>(`/api/w/${workspaceId}/resources/repositories`, {
        method: "POST",
        body: JSON.stringify({
            parent_id: input.parentId,
            full_name: input.fullName,
            on_conflict: "keep_both",
        }),
    });
    return toResource(dto);
}

function toRepository(dto: RepositoryDto): Repository {
    return {
        resourceId: dto.resource_id,
        githubId: dto.github_id,
        fullName: dto.full_name,
        htmlUrl: dto.html_url,
        branch: dto.branch,
        private: dto.private,
        state: dto.state,
        commitSha: dto.commit_sha,
        fetchedAt: optionalDate(dto.fetched_at),
        checkedAt: optionalDate(dto.checked_at),
        attemptedAt: optionalDate(dto.attempted_at),
        error: dto.error,
    };
}

export async function getRepository(workspaceId: string, resourceId: string): Promise<Repository> {
    return toRepository(await request<RepositoryDto>(`/api/w/${workspaceId}/resources/${resourceId}/repository`));
}

// Fetches the newest commit now; the returned state is "fetching".
export async function syncRepository(workspaceId: string, resourceId: string): Promise<Repository> {
    const dto = await request<RepositoryDto>(`/api/w/${workspaceId}/resources/${resourceId}/repository/sync`, {
        method: "POST",
    });
    return toRepository(dto);
}

export async function listRepoEntries(workspaceId: string, resourceId: string, path: string): Promise<RepoEntry[]> {
    const query = new URLSearchParams({ path });
    const dtos = await request<RepoEntryDto[]>(
        `/api/w/${workspaceId}/resources/${resourceId}/repository/entries?${query}`,
    );
    return dtos.map((dto) => ({
        name: dto.name,
        path: dto.path,
        kind: dto.kind,
        size: dto.size,
        mimeType: dto.mime_type,
        isText: dto.is_text,
        modifiedAt: new Date(dto.modified_at),
    }));
}

// The bytes of a repository file. `version` (the commit) makes a new copy a
// new URL.
export function repoContentUrl(
    workspaceId: string,
    resourceId: string,
    path: string,
    version: string,
    download = false,
): string {
    const query = new URLSearchParams({ path, v: version });
    if (download) query.set("download", "1");
    return `/api/w/${workspaceId}/resources/${resourceId}/repository/content?${query}`;
}

export async function readRepoText(workspaceId: string, resourceId: string, path: string, version: string): Promise<string> {
    const response = await fetch(repoContentUrl(workspaceId, resourceId, path, version));
    if (!response.ok) {
        const body: unknown = await response.json().catch(() => null);
        const code =
            typeof body === "object" && body !== null && "error" in body && typeof body.error === "string"
                ? body.error
                : "unknown";
        throw new ApiError(
            response.status,
            code,
            typeof body === "object" && body !== null ? (body as Record<string, unknown>) : {},
        );
    }
    return response.text();
}

type RepositoryCloneDto = {
    id: string;
    path: string;
    created_at: string;
    exists: boolean;
};

function toRepositoryClone(dto: RepositoryCloneDto): RepositoryClone {
    return { id: dto.id, path: dto.path, createdAt: new Date(dto.created_at), exists: dto.exists };
}

export async function listRepositoryClones(workspaceId: string, resourceId: string): Promise<RepositoryClone[]> {
    const dtos = await request<RepositoryCloneDto[]>(`/api/w/${workspaceId}/resources/${resourceId}/repository/clones`);
    return dtos.map(toRepositoryClone);
}

// Clones the repository with git into a new folder `name` inside
// `parentPath`. Resolves when the clone is done.
export async function cloneRepository(workspaceId: string, input: CloneRepositoryInput): Promise<RepositoryClone> {
    const dto = await request<RepositoryCloneDto>(`/api/w/${workspaceId}/resources/${input.resourceId}/repository/clones`, {
        method: "POST",
        body: JSON.stringify({ parent_path: input.parentPath, name: input.name }),
    });
    return toRepositoryClone(dto);
}

// Takes a clone off the list; its files stay.
export async function forgetRepositoryClone(workspaceId: string, resourceId: string, cloneId: string): Promise<void> {
    await request<void>(`/api/w/${workspaceId}/resources/${resourceId}/repository/clones/${cloneId}`, { method: "DELETE" });
}

// The subfolders of a folder on this computer; "" is the home folder.
export async function listLocalFolders(path: string): Promise<LocalFolder> {
    const query = new URLSearchParams({ path });
    const dto = await request<{ path: string; parent: string | null; home: string; folders: string[] }>(
        `/api/local-folders?${query}`,
    );
    return { path: dto.path, parent: dto.parent, home: dto.home, folders: dto.folders };
}

// How many commits a page of history holds, mirrored from the backend.
export const COMMITS_PER_PAGE = 50;

type RepoCommitDto = {
    sha: string;
    parents: string[];
    message: string;
    author_name: string;
    author_login: string;
    avatar_url: string;
    date: string;
    html_url: string;
};

// A page (from 1) of the history of the repository's branch, from GitHub.
export async function listRepoCommits(workspaceId: string, resourceId: string, page: number): Promise<RepoCommit[]> {
    const dtos = await request<RepoCommitDto[]>(`/api/w/${workspaceId}/resources/${resourceId}/repository/commits?page=${page}`);
    return dtos.map((dto) => ({
        sha: dto.sha,
        parents: dto.parents,
        message: dto.message,
        authorName: dto.author_name,
        authorLogin: dto.author_login,
        avatarUrl: dto.avatar_url,
        date: new Date(dto.date),
        htmlUrl: dto.html_url,
    }));
}

type LabelDto = {
    id: string;
    project_id: string;
    name: string;
    color: LabelColor;
    position: string;
};

function toLabel(dto: LabelDto): Label {
    return {
        id: dto.id,
        projectId: dto.project_id,
        name: dto.name,
        color: dto.color,
        position: dto.position,
    };
}

export async function listLabels(workspaceId: string, projectId: string): Promise<Label[]> {
    const dtos = await request<LabelDto[]>(`/api/w/${workspaceId}/projects/${projectId}/labels`);
    return dtos.map(toLabel);
}

export async function createLabel(
    workspaceId: string,
    projectId: string,
    input: CreateLabelInput,
): Promise<Label> {
    const dto = await request<LabelDto>(`/api/w/${workspaceId}/projects/${projectId}/labels`, {
        method: "POST",
        body: JSON.stringify(input),
    });
    return toLabel(dto);
}

export async function updateLabel(
    workspaceId: string,
    labelId: string,
    input: UpdateLabelInput,
): Promise<Label> {
    const dto = await request<LabelDto>(`/api/w/${workspaceId}/labels/${labelId}`, {
        method: "PATCH",
        body: JSON.stringify(input),
    });
    return toLabel(dto);
}

export async function deleteLabel(workspaceId: string, labelId: string): Promise<void> {
    await request<void>(`/api/w/${workspaceId}/labels/${labelId}`, { method: "DELETE" });
}

// --- AI assistant ---

type AiConnectionDto = {
    id: string;
    name: string;
    provider: AiProvider;
    preset: AiPreset;
    base_url: string;
    has_key: boolean;
    created_at: string;
    updated_at: string;
};

type AiChatDto = {
    id: string;
    title: string;
    connection_id: string | null;
    model: string;
    generating: boolean;
    created_at: string;
    updated_at: string;
};

type AiAttachmentDto = {
    id: string;
    kind: AiAttachmentKind;
    target_id: string;
    path: string | null;
    label: string;
    last_status: AiAttachmentStatus;
    missing: boolean;
    project_id: string | null;
    plan_id: string | null;
};

type AiMessageDto = {
    id: string;
    role: "user" | "assistant";
    content: string;
    status: AiMessageStatus;
    error_code: string | null;
    connection_id: string | null;
    model: string | null;
    created_at: string;
    attachments: AiAttachmentDto[];
};

function toAiConnection(dto: AiConnectionDto): AiConnection {
    return {
        id: dto.id,
        name: dto.name,
        provider: dto.provider,
        preset: dto.preset,
        baseUrl: dto.base_url,
        hasKey: dto.has_key,
        createdAt: new Date(dto.created_at),
        updatedAt: new Date(dto.updated_at),
    };
}

function toAiChat(dto: AiChatDto): AiChat {
    return {
        id: dto.id,
        title: dto.title,
        connectionId: dto.connection_id,
        model: dto.model,
        generating: dto.generating,
        createdAt: new Date(dto.created_at),
        updatedAt: new Date(dto.updated_at),
    };
}

function toAiAttachment(dto: AiAttachmentDto): AiAttachment {
    return {
        id: dto.id,
        kind: dto.kind,
        targetId: dto.target_id,
        path: dto.path,
        label: dto.label,
        lastStatus: dto.last_status,
        missing: dto.missing,
        projectId: dto.project_id,
        planId: dto.plan_id,
    };
}

function toAiMessage(dto: AiMessageDto): AiMessage {
    return {
        id: dto.id,
        role: dto.role,
        content: dto.content,
        status: dto.status,
        errorCode: dto.error_code,
        connectionId: dto.connection_id,
        model: dto.model,
        createdAt: new Date(dto.created_at),
        attachments: dto.attachments.map(toAiAttachment),
    };
}

export async function listAiConnections(): Promise<AiConnection[]> {
    const dtos = await request<AiConnectionDto[]>("/api/ai/connections");
    return dtos.map(toAiConnection);
}

export async function createAiConnection(
    input: CreateAiConnectionInput,
): Promise<AiConnection> {
    const dto = await request<AiConnectionDto>("/api/ai/connections", {
        method: "POST",
        body: JSON.stringify({
            name: input.name,
            preset: input.preset,
            base_url: input.baseUrl,
            api_key: input.apiKey ?? "",
        }),
    });
    return toAiConnection(dto);
}

export async function updateAiConnection(
    id: string,
    input: UpdateAiConnectionInput,
): Promise<AiConnection> {
    const dto = await request<AiConnectionDto>(`/api/ai/connections/${id}`, {
        method: "PATCH",
        body: JSON.stringify({
            name: input.name,
            base_url: input.baseUrl,
            api_key: input.apiKey,
        }),
    });
    return toAiConnection(dto);
}

export async function deleteAiConnection(id: string): Promise<void> {
    await request<void>(`/api/ai/connections/${id}`, { method: "DELETE" });
}

export async function listAiModels(id: string): Promise<string[]> {
    const dto = await request<{ models: string[] }>(
        `/api/ai/connections/${id}/models`,
    );
    return dto.models;
}

// Lists the models of settings that are not saved (the Test button).
export async function testAiConnection(
    input: TestAiConnectionInput,
): Promise<string[]> {
    const dto = await request<{ models: string[] }>(
        "/api/ai/connections/test",
        {
            method: "POST",
            body: JSON.stringify({
                preset: input.preset,
                base_url: input.baseUrl,
                api_key: input.apiKey ?? "",
            }),
        },
    );
    return dto.models;
}

export async function listAiChats(
    query: string,
    signal?: AbortSignal,
): Promise<AiChat[]> {
    const params = new URLSearchParams({ q: query });
    const dtos = await request<AiChatDto[]>(`/api/ai/chats?${params}`, {
        signal,
    });
    return dtos.map(toAiChat);
}

export async function getAiChat(id: string): Promise<AiChatDetail> {
    const dto = await request<{ chat: AiChatDto; messages: AiMessageDto[] }>(
        `/api/ai/chats/${id}`,
    );
    return { chat: toAiChat(dto.chat), messages: dto.messages.map(toAiMessage) };
}

function aiSendBody(input: AiSendInput) {
    return JSON.stringify({
        connection_id: input.connectionId,
        model: input.model,
        content: input.content,
        attachments: input.attachments.map((a) => ({
            kind: a.kind,
            target_id: a.targetId,
            path: a.path ?? "",
        })),
    });
}

export async function createAiChat(input: AiSendInput): Promise<AiSendResult> {
    const dto = await request<{
        chat: AiChatDto;
        user_message: { id: string };
        assistant_message: { id: string };
    }>("/api/ai/chats", { method: "POST", body: aiSendBody(input) });
    return {
        chat: toAiChat(dto.chat),
        userMessageId: dto.user_message.id,
        assistantMessageId: dto.assistant_message.id,
    };
}

export async function sendAiMessage(
    chatId: string,
    input: AiSendInput,
): Promise<void> {
    await request<unknown>(`/api/ai/chats/${chatId}/messages`, {
        method: "POST",
        body: aiSendBody(input),
    });
}

export async function regenerateAiMessage(
    chatId: string,
    input: { connectionId: string; model: string },
): Promise<void> {
    await request<unknown>(`/api/ai/chats/${chatId}/regenerate`, {
        method: "POST",
        body: JSON.stringify({
            connection_id: input.connectionId,
            model: input.model,
        }),
    });
}

export async function stopAiChat(chatId: string): Promise<void> {
    await request<void>(`/api/ai/chats/${chatId}/stop`, { method: "POST" });
}

export async function renameAiChat(
    chatId: string,
    title: string,
): Promise<AiChat> {
    const dto = await request<AiChatDto>(`/api/ai/chats/${chatId}`, {
        method: "PATCH",
        body: JSON.stringify({ title }),
    });
    return toAiChat(dto);
}

export async function deleteAiChat(chatId: string): Promise<void> {
    await request<void>(`/api/ai/chats/${chatId}`, { method: "DELETE" });
}

export async function getAiStatus(): Promise<string | null> {
    const dto = await request<{ active_chat_id: string | null }>(
        "/api/ai/status",
    );
    return dto.active_chat_id;
}

// Reads the answer being written for a chat: what exists so far, then every
// new piece, then the end. Resolves when the stream ends or nothing is being
// written (204); closing the stream (abort) does not stop the answer.
export async function streamAiChat(
    chatId: string,
    handlers: AiStreamHandlers,
    signal: AbortSignal,
): Promise<void> {
    const response = await fetch(`/api/ai/chats/${chatId}/stream`, { signal });
    if (response.status === 204) return;
    if (!response.ok || !response.body) {
        const body: unknown = await response.json().catch(() => null);
        const code =
            typeof body === "object" &&
            body !== null &&
            "error" in body &&
            typeof body.error === "string"
                ? body.error
                : "unknown";
        throw new ApiError(
            response.status,
            code,
            typeof body === "object" && body !== null ? (body as Record<string, unknown>) : {},
        );
    }
    const reader = response.body.getReader();
    const decoder = new TextDecoder();
    let buffer = "";
    for (;;) {
        const { done, value } = await reader.read();
        if (done) return;
        buffer += decoder.decode(value, { stream: true });
        let end = buffer.indexOf("\n\n");
        while (end !== -1) {
            dispatchAiEvent(buffer.slice(0, end), handlers);
            buffer = buffer.slice(end + 2);
            end = buffer.indexOf("\n\n");
        }
    }
}

function dispatchAiEvent(block: string, handlers: AiStreamHandlers) {
    let event = "";
    let data = "";
    for (const line of block.split("\n")) {
        if (line.startsWith("event:")) event = line.slice(6).trim();
        else if (line.startsWith("data:")) data += line.slice(5).trim();
    }
    if (event === "" || data === "") return; // a comment (ping)
    const payload: unknown = JSON.parse(data);
    if (typeof payload !== "object" || payload === null) return;
    const field = (name: string) =>
        name in payload && typeof (payload as Record<string, unknown>)[name] === "string"
            ? ((payload as Record<string, unknown>)[name] as string)
            : "";
    if (event === "snapshot")
        handlers.onSnapshot(field("message_id"), field("content"));
    else if (event === "delta") handlers.onDelta(field("text"));
    else if (event === "done")
        handlers.onDone(field("message_id"), field("status") as AiMessageStatus);
}

// Workspace administration: roles, members, teams and access lists.

type AccessDto = { restricted: boolean; role_ids: string[]; team_ids: string[] };

function toAccessDto(a: AccessList): AccessDto {
    return { restricted: a.restricted, role_ids: a.roleIds, team_ids: a.teamIds };
}

function toAccess(d: AccessDto): AccessList {
    return { restricted: d.restricted, roleIds: d.role_ids, teamIds: d.team_ids };
}

type RoleDto = { id: string; name: string; system_key: string | null; permissions: string[] };

function toRole(d: RoleDto): Role {
    return { id: d.id, name: d.name, systemKey: d.system_key, permissions: d.permissions };
}

export async function listRoles(ws: string): Promise<Role[]> {
    return (await request<RoleDto[]>(`/api/w/${ws}/roles`)).map(toRole);
}

export async function createRole(ws: string, input: { name: string; permissions: string[] }): Promise<Role> {
    const dto = await request<RoleDto>(`/api/w/${ws}/roles`, { method: "POST", body: JSON.stringify(input) });
    return toRole(dto);
}

export async function updateRole(ws: string, id: string, input: UpdateRoleInput): Promise<Role> {
    const dto = await request<RoleDto>(`/api/w/${ws}/roles/${id}`, { method: "PATCH", body: JSON.stringify(input) });
    return toRole(dto);
}

export async function deleteRole(ws: string, id: string): Promise<void> {
    await request<void>(`/api/w/${ws}/roles/${id}`, { method: "DELETE" });
}

type MemberDto = {
    id: string;
    user_id: string;
    display_name: string;
    role_id: string;
    role_name: string;
    team_ids: string[] | null;
};

function toMember(d: MemberDto): Member {
    return {
        id: d.id,
        userId: d.user_id,
        displayName: d.display_name,
        roleId: d.role_id,
        roleName: d.role_name,
        teamIds: d.team_ids ?? [],
    };
}

export async function listMembers(ws: string): Promise<Member[]> {
    return (await request<MemberDto[]>(`/api/w/${ws}/members`)).map(toMember);
}

export async function updateMemberRole(ws: string, id: string, roleId: string): Promise<Member> {
    const dto = await request<MemberDto>(`/api/w/${ws}/members/${id}`, {
        method: "PATCH",
        body: JSON.stringify({ role_id: roleId }),
    });
    return toMember(dto);
}

export async function removeMember(ws: string, id: string): Promise<void> {
    await request<void>(`/api/w/${ws}/members/${id}`, { method: "DELETE" });
}

export async function leaveWorkspace(ws: string): Promise<void> {
    await request<void>(`/api/w/${ws}/members/leave`, { method: "POST" });
}

export async function listTeams(ws: string): Promise<Team[]> {
    return request<Team[]>(`/api/w/${ws}/teams`);
}

export async function createTeam(ws: string, name: string): Promise<Team> {
    return request<Team>(`/api/w/${ws}/teams`, { method: "POST", body: JSON.stringify({ name }) });
}

export async function renameTeam(ws: string, id: string, name: string): Promise<Team> {
    return request<Team>(`/api/w/${ws}/teams/${id}`, { method: "PATCH", body: JSON.stringify({ name }) });
}

export async function deleteTeam(ws: string, id: string): Promise<void> {
    await request<void>(`/api/w/${ws}/teams/${id}`, { method: "DELETE" });
}

type TeamMemberDto = { membership_id: string; user_id: string; display_name: string; role: TeamRole };

export async function listTeamMembers(ws: string, teamId: string): Promise<TeamMember[]> {
    const dtos = await request<TeamMemberDto[]>(`/api/w/${ws}/teams/${teamId}/members`);
    return dtos.map((d) => ({
        membershipId: d.membership_id,
        userId: d.user_id,
        displayName: d.display_name,
        role: d.role,
    }));
}

// Adds the member, or changes their role in the team.
export async function setTeamMember(ws: string, teamId: string, membershipId: string, role: TeamRole): Promise<void> {
    await request<void>(`/api/w/${ws}/teams/${teamId}/members`, {
        method: "POST",
        body: JSON.stringify({ membership_id: membershipId, role }),
    });
}

export async function removeTeamMember(ws: string, teamId: string, membershipId: string): Promise<void> {
    await request<void>(`/api/w/${ws}/teams/${teamId}/members/${membershipId}`, { method: "DELETE" });
}

// planId set: the access list of that plan, else of the project.
function accessPath(ws: string, projectId: string, planId?: string) {
    return `/api/w/${ws}/projects/${projectId}${planId ? `/plans/${planId}` : ""}/access`;
}

export async function getAccess(ws: string, projectId: string, planId?: string): Promise<AccessList> {
    return toAccess(await request<AccessDto>(accessPath(ws, projectId, planId)));
}

export async function putAccess(ws: string, projectId: string, access: AccessList, planId?: string): Promise<AccessList> {
    const dto = await request<AccessDto>(accessPath(ws, projectId, planId), {
        method: "PUT",
        body: JSON.stringify(toAccessDto(access)),
    });
    return toAccess(dto);
}

// Account, sync and invitations (docs/server.md §6).

type ServerInfoDto = {
    configured: boolean;
    server_url: string;
    logged_in: boolean;
    email: string;
    user_id: string;
    needs_resolve: boolean;
};

export async function getServerInfo(): Promise<ServerInfo> {
    const d = await request<ServerInfoDto>("/api/server");
    return {
        configured: d.configured,
        serverUrl: d.server_url,
        loggedIn: d.logged_in,
        email: d.email,
        needsResolve: d.needs_resolve,
    };
}

type LoginResultDto = { ok?: boolean; needs_resolve?: boolean; backup_path?: string };

function toLoginResult(d: LoginResultDto): LoginResult {
    return { needsResolve: d.needs_resolve ?? false, backupPath: d.backup_path ?? "" };
}

export async function registerServer(input: {
    email: string;
    password: string;
    displayName: string;
}): Promise<LoginResult> {
    return toLoginResult(
        await request<LoginResultDto>("/api/server/register", {
            method: "POST",
            body: JSON.stringify({
                email: input.email,
                password: input.password,
                display_name: input.displayName,
            }),
        }),
    );
}

export async function loginServer(input: { email: string; password: string }): Promise<LoginResult> {
    return toLoginResult(
        await request<LoginResultDto>("/api/server/login", {
            method: "POST",
            body: JSON.stringify(input),
        }),
    );
}

export async function resolveLogin(mode: "merge" | "replace"): Promise<LoginResult> {
    return toLoginResult(
        await request<LoginResultDto>("/api/server/login/resolve", {
            method: "POST",
            body: JSON.stringify({ mode }),
        }),
    );
}

export async function logoutServer(): Promise<void> {
    await request<void>("/api/server/logout", { method: "POST" });
}

type DeviceDto = {
    id: string;
    device_name: string;
    created_at: string;
    last_used_at: string | null;
    current: boolean;
};

export async function listDevices(): Promise<Device[]> {
    return (await request<DeviceDto[]>("/api/server/devices")).map((d) => ({
        id: d.id,
        name: d.device_name,
        lastUsedAt: d.last_used_at ? new Date(d.last_used_at) : null,
        current: d.current,
    }));
}

export async function revokeDevice(id: string): Promise<void> {
    await request<void>(`/api/server/devices/${id}`, { method: "DELETE" });
}

type SyncStatusDto = {
    state: SyncState;
    workspaces: {
        workspace_id: string;
        state: string;
        pending: number;
        rejected: { table: string; reason: string; at: string }[] | null;
    }[];
};

export async function getSyncStatus(): Promise<SyncStatus> {
    const d = await request<SyncStatusDto>("/api/sync/status");
    return {
        state: d.state,
        workspaces: (d.workspaces ?? []).map((w) => ({
            workspaceId: w.workspace_id,
            state: w.state,
            pending: w.pending,
            rejected: w.rejected ?? [],
        })),
    };
}

export async function createWorkspace(name: string): Promise<{ id: string; name: string; kind: string }> {
    return request("/api/workspaces", { method: "POST", body: JSON.stringify({ name }) });
}

type InvitationDto = {
    id: string;
    email: string;
    role_id: string;
    role_name: string;
    expires_at: string;
};

export async function listInvitations(ws: string): Promise<Invitation[]> {
    return (await request<InvitationDto[]>(`/api/w/${ws}/invitations`)).map((d) => ({
        id: d.id,
        email: d.email,
        roleName: d.role_name,
        expiresAt: new Date(d.expires_at),
    }));
}

// `link` is only set when the server runs in development mail mode.
export async function createInvitation(
    ws: string,
    input: { email: string; roleId: string },
): Promise<{ link: string | null }> {
    const d = await request<{ link?: string }>(`/api/w/${ws}/invitations`, {
        method: "POST",
        body: JSON.stringify({ email: input.email, role_id: input.roleId }),
    });
    return { link: d.link ?? null };
}

export async function revokeInvitation(ws: string, id: string): Promise<void> {
    await request<void>(`/api/w/${ws}/invitations/${id}`, { method: "DELETE" });
}
