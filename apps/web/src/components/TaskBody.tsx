import { lazy, Suspense, useEffect, useState } from "react";
import { FiAlertTriangle, FiCalendar, FiCheck, FiFlag, FiLayers, FiPlay, FiTag } from "react-icons/fi";
import { Link } from "react-router";
import { ApiError } from "../api/client";
import { useChangeTaskStatus } from "../hooks/useChangeTaskStatus";
import { openPalette, setPaletteContext } from "../hooks/useCommandPalette";
import { usePlan } from "../hooks/usePlans";
import { useProject } from "../hooks/useProjects";
import { useShortcut } from "../hooks/useShortcut";
import { useSetTaskDone, useUpdateTask } from "../hooks/useTasks";
import { useCurrentWorkspace } from "../hooks/useCurrentWorkspace";
import { PERM } from "../util/permissions";
import { useTranslate } from "../hooks/useTranslate";
import type { Status } from "../types/status";
import type { PlanTask, UpdateTaskInput } from "../types/task";
import { fromDateInputValue, toDateInputValue } from "../util/date";
import { taskKey } from "../util/taskKey";
import { DatePicker } from "./DatePicker";
import { FormError } from "./FormError";
import { LabelsSelect } from "./LabelsSelect";
import { Pill } from "./Pill";
import { PrioritySelect } from "./PrioritySelect";
import { PropertySelect } from "./PropertySelect";
import { Skeleton } from "./Skeleton";
import { SubtaskList } from "./SubtaskList";
import { TaskActivity } from "./TaskActivity";
import { TaskMetaRow } from "./TaskMetaRow";
import { TaskRelations } from "./TaskRelations";
import { TaskPropertyRow } from "./TaskPropertyRow";
import { TaskResourceSection } from "./TaskResourceSection";
import { TaskSection } from "./TaskSection";
import { useWorkspaceId } from "../hooks/useWorkspaceId";

// The editor pulls in TipTap, so it loads only once a task opens.
const MarkdownEditor = lazy(() =>
    import("./MarkdownEditor").then((module) => ({
        default: module.MarkdownEditor,
    })),
);

type TaskBodyProps = {
    projectId: string;
    planId: string;
    task: PlanTask;
    statuses: Status[];
    // Wide layout: the properties move to a column on the right.
    full: boolean;
};

// The content of a task, shared by the peek and the full page. Fields are
// saved as soon as they are left or changed.
export function TaskBody({ projectId, planId, task, statuses, full }: TaskBodyProps) {
    const ws = useWorkspaceId();
    const t = useTranslate();
    const project = useProject(projectId);
    const plan = usePlan(projectId, planId);
    const update = useUpdateTask();
    const canEdit = useCurrentWorkspace().can(PERM.taskEdit);
    const setDone = useSetTaskDone(projectId, planId);
    const changeStatus = useChangeTaskStatus(projectId, planId, statuses);
    const [title, setTitle] = useState(task.title);
    const [description, setDescription] = useState(task.description);
    // Bumped by the D shortcut to open the due date calendar.
    const [dueDateRequest, setDueDateRequest] = useState(0);
    const isDone = task.completedAt !== null;
    const key = taskKey(project.data?.identifier ?? "", task.number);

    // The palette offers this task's actions while it is open.
    useEffect(() => {
        setPaletteContext({
            kind: "task",
            taskId: task.id,
            projectId,
            planId,
            title: task.title,
        });
        return () => setPaletteContext(null);
    }, [task.id, task.title, projectId, planId]);

    useShortcut({ key: "s", inModal: true }, () => openPalette("status"));
    useShortcut({ key: "p", inModal: true }, () => openPalette("priority"));
    useShortcut({ key: "l", inModal: true }, () => openPalette("labels"));
    useShortcut({ key: "d", inModal: true }, () => setDueDateRequest((n) => n + 1));

    function save(input: UpdateTaskInput) {
        update.mutate({ taskId: task.id, input });
    }

    function saveTitle() {
        const next = title.trim();
        if (next === "") {
            setTitle(task.title);
            return;
        }
        if (next !== task.title) save({ title: next });
    }

    function saveDescription() {
        if (description !== task.description) save({ description });
    }

    const touchedDates =
        update.variables?.input.startDate !== undefined ||
        update.variables?.input.dueDate !== undefined;
    const errorMessage =
        update.error instanceof ApiError &&
        update.error.message === "invalid_input"
            ? t(touchedDates ? "task.detail.dateRangeError" : "plan.task.create.invalid")
            : update.error || setDone.error || changeStatus.error
              ? t("task.detail.saveError")
              : null;

    const main = (
        <div className="flex min-w-0 flex-col gap-4">
            <p className="flex items-center gap-1 text-caption text-fg-subtle">
                <Link
                    to={`/w/${ws}/projects/${projectId}`}
                    className="truncate hover:text-fg"
                >
                    {project.data?.name}
                </Link>
                <span aria-hidden>▸</span>
                <Link
                    to={`/w/${ws}/projects/${projectId}/plans/${planId}`}
                    className="truncate hover:text-fg"
                >
                    {plan.data?.name}
                </Link>
                {key && (
                    <>
                        <span aria-hidden>▸</span>
                        <span>{key}</span>
                    </>
                )}
            </p>

            <div className="flex items-start gap-3">
                <button
                    type="button"
                    role="checkbox"
                    aria-checked={isDone}
                    aria-label={t(isDone ? "task.detail.markOpen" : "task.detail.markDone")}
                    title={t(isDone ? "task.detail.markOpen" : "task.detail.markDone")}
                    disabled={setDone.isPending || !canEdit}
                    onClick={() => setDone.mutate({ taskId: task.id, done: !isDone })}
                    className={`mt-2 flex size-5 shrink-0 cursor-pointer items-center justify-center rounded-full border-2 transition-colors disabled:cursor-not-allowed ${
                        isDone
                            ? "border-success bg-success text-white"
                            : "border-line-strong text-transparent hover:border-success hover:text-success"
                    }`}
                >
                    <FiCheck aria-hidden className="size-3" />
                </button>
                <textarea
                    aria-label={t("form.title")}
                    placeholder={t("task.detail.titlePlaceholder")}
                    value={title}
                    rows={1}
                    readOnly={!canEdit}
                    onChange={(event) =>
                        setTitle(event.target.value.replace(/\n/g, ""))
                    }
                    onBlur={saveTitle}
                    onKeyDown={(event) => {
                        if (event.key === "Enter") {
                            event.preventDefault();
                            event.currentTarget.blur();
                        }
                    }}
                    className={`field-sizing-content w-full resize-none rounded-md border border-transparent px-2 py-1 text-xl font-semibold wrap-break-word hover:border-line focus:border-line-strong focus:outline-none ${
                        isDone ? "text-fg-subtle" : "text-fg"
                    }`}
                />
            </div>

            {!full && (
                <TaskMetaRow
                    task={task}
                    projectId={projectId}
                    planId={planId}
                    statuses={statuses}
                    dueDateRequest={dueDateRequest}
                />
            )}

            <div inert={!canEdit} className="flex flex-col gap-1.5">
                <Suspense fallback={<Skeleton className="min-h-40" />}>
                    <MarkdownEditor
                        id="task-detail-description"
                        placeholder={t("task.detail.descriptionPlaceholder")}
                        value={description}
                        onChange={setDescription}
                        onBlur={saveDescription}
                    />
                </Suspense>
            </div>
            <FormError message={errorMessage} />

            <TaskSection title={t("task.detail.subtasks")} count={task.subtaskCount}>
                <SubtaskList taskId={task.id} />
            </TaskSection>
            <TaskSection title={t("resources.title")}>
                <TaskResourceSection taskId={task.id} />
            </TaskSection>
            <TaskSection title={t("task.relations.title")}>
                <TaskRelations taskId={task.id} />
            </TaskSection>
            <TaskSection title={t("task.activity.title")} count={task.commentCount}>
                <TaskActivity taskId={task.id} />
            </TaskSection>
        </div>
    );

    if (!full) return <div className="px-8 py-5">{main}</div>;

    return (
        <div className="grid grid-cols-1 gap-8 px-8 py-5 lg:grid-cols-[1fr_22rem]">
            {main}
            <aside
                aria-label={t("task.detail.properties")}
                inert={!canEdit}
                className="flex flex-col gap-1 self-start lg:sticky lg:top-0"
            >
                <TaskPropertyRow
                    icon={<FiFlag />}
                    label={t("plan.task.create.status")}
                >
                    <PropertySelect
                        variant="ghost"
                        ariaLabel={t("plan.task.create.status")}
                        placeholder={t("plan.task.create.status")}
                        value={task.statusId}
                        onChange={(value) =>
                            typeof value === "string" &&
                            !changeStatus.isPending &&
                            changeStatus.change(task, value)
                        }
                        options={statuses.map((status) => ({
                            value: status.id,
                            label: status.title,
                            icon: (
                                <span
                                    aria-hidden
                                    className="size-2.5 rounded-full"
                                    style={{ backgroundColor: status.color }}
                                />
                            ),
                        }))}
                    />
                </TaskPropertyRow>
                <TaskPropertyRow
                    icon={<FiAlertTriangle />}
                    label={t("task.property.priority")}
                >
                    <PrioritySelect
                        variant="ghost"
                        value={task.priority}
                        onChange={(priority) => save({ priority })}
                    />
                </TaskPropertyRow>
                <TaskPropertyRow
                    icon={<FiTag />}
                    label={t("task.property.labels")}
                >
                    <LabelsSelect
                        variant="ghost"
                        projectId={projectId}
                        value={task.labelIds}
                        onChange={(labelIds) => save({ labelIds })}
                    />
                </TaskPropertyRow>
                <TaskPropertyRow
                    icon={<FiLayers />}
                    label={t("task.property.category")}
                >
                    <Pill>{t(`status.category.${task.statusCategory}`)}</Pill>
                </TaskPropertyRow>
                <TaskPropertyRow
                    icon={<FiPlay />}
                    label={t("task.property.startDate")}
                >
                    <DatePicker
                        label={t("form.startDate")}
                        value={toDateInputValue(task.startDate)}
                        onChange={(value) =>
                            save({ startDate: fromDateInputValue(value) })
                        }
                    />
                </TaskPropertyRow>
                <TaskPropertyRow
                    icon={<FiCalendar />}
                    label={t("task.property.dueDate")}
                >
                    <DatePicker
                        label={t("form.dueDate")}
                        value={toDateInputValue(task.dueDate)}
                        openRequest={dueDateRequest}
                        onChange={(value) =>
                            save({ dueDate: fromDateInputValue(value) })
                        }
                    />
                </TaskPropertyRow>
            </aside>
        </div>
    );
}
