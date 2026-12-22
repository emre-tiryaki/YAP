import { FiCopy, FiRefreshCw } from "react-icons/fi";
import { TbSparkles } from "react-icons/tb";
import { aiErrorCodeKey } from "../hooks/useAi";
import { pushInfoToast } from "../hooks/useToasts";
import { useTranslate } from "../hooks/useTranslate";
import type { AiAttachment, AiMessage as AiMessageData } from "../types/ai";
import { AiAttachmentChip } from "./AiAttachmentChip";
import { Button } from "./Button";
import { Tooltip } from "./Tooltip";
import { MarkdownView } from "./MarkdownView";
import { useWorkspaceId } from "../hooks/useWorkspaceId";

function attachmentHref(ws: string, a: AiAttachment): string | null {
    switch (a.kind) {
        case "task":
            return a.projectId && a.planId
                ? `/w/${ws}/projects/${a.projectId}/plans/${a.planId}/tasks/${a.targetId}`
                : null;
        case "plan":
            return a.projectId ? `/w/${ws}/projects/${a.projectId}/plans/${a.targetId}` : null;
        case "project":
            return `/w/${ws}/projects/${a.targetId}`;
        case "resource":
        case "repo_file":
            return `/w/${ws}/resources/${a.targetId}`;
    }
}

type AiMessageProps = {
    message: AiMessageData;
    // The text received so far while the answer is being written.
    liveContent: string | null;
    // Offered on the last answer when nothing is being generated.
    onRegenerate: (() => void) | null;
};

export function AiMessage({ message, liveContent, onRegenerate }: AiMessageProps) {
    const ws = useWorkspaceId();
    const t = useTranslate();

    if (message.role === "user") {
        return (
            <div className="flex flex-col items-end gap-1.5">
                {message.attachments.length > 0 && (
                    <div className="flex max-w-[80%] flex-wrap justify-end gap-1.5">
                        {message.attachments.map((a) => (
                            <AiAttachmentChip
                                key={a.id}
                                kind={a.kind}
                                label={a.label}
                                href={attachmentHref(ws, a)}
                                missing={a.missing}
                                status={a.lastStatus}
                            />
                        ))}
                    </div>
                )}
                <p className="max-w-[80%] rounded-xl rounded-br-sm bg-layer-3 px-3.5 py-2 text-sm whitespace-pre-wrap text-fg">
                    {message.content}
                </p>
            </div>
        );
    }

    const streaming = message.status === "streaming";
    const content = streaming ? (liveContent ?? message.content) : message.content;

    async function copy() {
        try {
            await navigator.clipboard.writeText(message.content);
            pushInfoToast(t("assistant.message.copy"), t("assistant.message.copied"));
        } catch {
            // Clipboard refused: nothing to confirm.
        }
    }

    return (
        <div className="flex gap-3">
            <span
                aria-hidden
                className="mt-0.5 flex size-6 shrink-0 items-center justify-center rounded-full border border-line bg-layer-1 text-fg-muted"
            >
                <TbSparkles />
            </span>
            <div className="flex min-w-0 flex-1 flex-col gap-1">
            {/* Plain text while streaming: markdown is parsed once it is whole. */}
            {streaming ? (
                <p
                    aria-live="polite"
                    className="px-1 text-sm whitespace-pre-wrap text-fg"
                >
                    {content || t("assistant.chat.generating")}
                </p>
            ) : (
                content !== "" && <MarkdownView markdown={content} />
            )}
            {message.status === "error" && (
                <p role="alert" className="px-1 text-body-xs text-danger">
                    {t(aiErrorCodeKey(message.errorCode))}
                </p>
            )}
            {(message.status === "stopped" || message.status === "interrupted") && (
                <p className="px-1 text-caption text-fg-muted">
                    {t(
                        message.status === "stopped"
                            ? "assistant.message.stopped"
                            : "assistant.message.interrupted",
                    )}
                </p>
            )}
            {!streaming && (
                <div className="flex items-center gap-1 px-1 opacity-60 transition-opacity focus-within:opacity-100 hover:opacity-100">
                    {message.content !== "" && (
                        <Tooltip label={t("assistant.message.copy")} side="top">
                            <Button
                                variant="ghost"
                                size="md"
                                aria-label={t("assistant.message.copy")}
                                onClick={() => void copy()}
                            >
                                <FiCopy aria-hidden />
                            </Button>
                        </Tooltip>
                    )}
                    {onRegenerate && (
                        <Tooltip label={t("assistant.message.regenerate")} side="top">
                            <Button
                                variant="ghost"
                                size="md"
                                aria-label={t("assistant.message.regenerate")}
                                onClick={onRegenerate}
                            >
                                <FiRefreshCw aria-hidden />
                            </Button>
                        </Tooltip>
                    )}
                    {message.model && (
                        <span className="ml-1 text-caption text-fg-placeholder">
                            {message.model}
                        </span>
                    )}
                </div>
            )}
            </div>
        </div>
    );
}