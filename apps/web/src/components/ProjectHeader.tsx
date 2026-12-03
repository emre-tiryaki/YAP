import { useState } from "react";
import { useTranslate } from "../hooks/useTranslate";
import type { CardAction } from "../types/cardAction";
import type { Project } from "../types/project";
import { CardMenu } from "./CardMenu";
import { ExpandableText } from "./ExpandableText";
import { ProjectDialogs } from "./ProjectDialogs";
import { ProjectIconButton } from "./ProjectIconButton";
import { Skeleton } from "./Skeleton";
import { useWorkspaceId } from "../hooks/useWorkspaceId";

type ProjectHeaderProps = {
    project: Project;
    planCount: number | undefined;
    onDeleted: () => void;
};

export function ProjectHeader({
    project,
    planCount,
    onDeleted,
}: ProjectHeaderProps) {
    const ws = useWorkspaceId();
    const t = useTranslate();
    const [action, setAction] = useState<CardAction | null>(null);

    return (
        <header className="mb-8 rounded-lg border border-gray-200 bg-white p-6 shadow-sm">
            <div className="flex items-start justify-between gap-3">
                <div className="flex min-w-0 items-center gap-3">
                    <ProjectIconButton project={project} />
                    <h1 className="min-w-0 text-2xl font-bold break-words">
                        {project.name}
                    </h1>
                </div>
                <CardMenu kind="project"
                    onSelect={setAction}
                    pin={{
                        kind: "project",
                        id: project.id,
                        label: project.name,
                        href: `/w/${ws}/projects/${project.id}`,
                    }}
                />
            </div>
            {project.description ? (
                <div className="mt-2">
                    <ExpandableText
                        text={project.description}
                        className="text-sm text-gray-600"
                    />
                </div>
            ) : (
                <p className="mt-2 text-sm text-gray-400 italic">
                    {t("project.noDescription")}
                </p>
            )}
            <dl className="mt-4 flex gap-6 text-xs text-gray-500">
                <div className="flex gap-1">
                    <dt className="font-semibold text-gray-900">
                        {project.taskCount}
                    </dt>
                    <dd>{t("workspace.projects.taskCount")}</dd>
                </div>
                <div className="flex gap-1">
                    <dt className="font-semibold text-gray-900">
                        {planCount ?? "–"}
                    </dt>
                    <dd>{t("project.plans.count")}</dd>
                </div>
            </dl>
            <ProjectDialogs
                project={project}
                action={action}
                onClose={() => setAction(null)}
                onDeleted={onDeleted}
            />
        </header>
    );
}

export function ProjectHeaderSkeleton() {
    return (
        <div
            aria-busy="true"
            className="mb-8 rounded-lg border border-line bg-surface-1 p-6 shadow-raised"
        >
            <Skeleton className="h-7 w-1/3" />
            <Skeleton className="mt-3 h-4 w-2/3" />
            <Skeleton className="mt-5 h-3 w-40" />
        </div>
    );
}
