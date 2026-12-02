import { screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { ApiError } from "../../src/api/client";
import { aiErrorCodeKey, aiErrorKey } from "../../src/hooks/useAi";
import en from "../../src/i18n/en.json";
import { jsonBody, mockFetch } from "../support/fetch";
import { renderWithProviders } from "../support/render";
import type { AiAttachment, AiMessage as AiMessageData } from "../../src/types/ai";
import { AiAttachmentChip } from "../../src/components/AiAttachmentChip";
import { AiChatList } from "../../src/components/AiChatList";
import { AiMessage } from "../../src/components/AiMessage";

// The rich markdown renderer needs a real editor; its output is not under test here.
vi.mock("../../src/components/MarkdownView", () => ({
    MarkdownView: ({ markdown }: { markdown: string }) => <div data-testid="markdown">{markdown}</div>,
}));

describe("AI error codes", () => {
    it.each([
        ["ai_busy", "ai.error.busy"],
        ["ai_key_missing", "ai.error.keyMissing"],
        ["ai_unreachable", "ai.error.unreachable"],
        ["ai_auth_failed", "ai.error.authFailed"],
        ["ai_rate_limited", "ai.error.rateLimited"],
        ["ai_model_not_found", "ai.error.modelNotFound"],
    ])("%s maps to %s", (code, key) => {
        expect(aiErrorCodeKey(code)).toBe(key);
        expect(key in en).toBe(true);
    });

    it("falls back to the generic error", () => {
        expect(aiErrorCodeKey(null)).toBe(aiErrorCodeKey("something_new"));
        expect(aiErrorKey(new Error("x"))).toBe("common.error");
        expect(aiErrorKey(new ApiError(429, "ai_rate_limited"))).toBe("ai.error.rateLimited");
    });
});

function message(overrides: Partial<AiMessageData> = {}): AiMessageData {
    return {
        id: "m1",
        role: "assistant",
        content: "Hello",
        status: "complete",
        errorCode: null,
        connectionId: "c1",
        model: "gpt-x",
        createdAt: new Date(),
        attachments: [],
        ...overrides,
    };
}

function attachment(overrides: Partial<AiAttachment> = {}): AiAttachment {
    return {
        id: "a1",
        kind: "task",
        targetId: "t1",
        path: null,
        label: "Fix bug",
        lastStatus: "included",
        missing: false,
        projectId: "p1",
        planId: "pl1",
        ...overrides,
    };
}

describe("AiMessage", () => {
    it("renders a user message with attachment chips that link to their targets", () => {
        renderWithProviders(
            <AiMessage
                message={message({ role: "user", content: "Look at this", attachments: [attachment(), attachment({ id: "a2", kind: "project", targetId: "p9", label: "Proj" })] })}
                liveContent={null}
                onRegenerate={null}
            />,
        );
        expect(screen.getByText("Look at this")).toBeInTheDocument();
        expect(screen.getByRole("link", { name: /Fix bug/ })).toHaveAttribute("href", "/w/ws1/projects/p1/plans/pl1/tasks/t1");
        expect(screen.getByRole("link", { name: /Proj/ })).toHaveAttribute("href", "/w/ws1/projects/p9");
    });

    it("does not link an attachment whose target is gone", () => {
        renderWithProviders(
            <AiMessage message={message({ role: "user", attachments: [attachment({ missing: true })] })} liveContent={null} onRegenerate={null} />,
        );
        expect(screen.queryByRole("link")).not.toBeInTheDocument();
        expect(screen.getByText("Fix bug")).toHaveClass("line-through");
    });

    it("shows a finished answer as markdown with the model name", () => {
        renderWithProviders(<AiMessage message={message()} liveContent={null} onRegenerate={null} />);
        expect(screen.getByTestId("markdown")).toHaveTextContent("Hello");
        expect(screen.getByText("gpt-x")).toBeInTheDocument();
    });

    it("shows live text while streaming, and a placeholder before the first token", () => {
        const streaming = message({ status: "streaming", content: "old" });
        const { rerender } = renderWithProviders(<AiMessage message={streaming} liveContent="Hel" onRegenerate={null} />);
        expect(screen.getByText("Hel")).toBeInTheDocument();
        expect(screen.queryByTestId("markdown")).not.toBeInTheDocument();
        expect(screen.queryByRole("button")).not.toBeInTheDocument();
        rerender(<AiMessage message={message({ status: "streaming", content: "" })} liveContent={null} onRegenerate={null} />);
        expect(screen.getByText(en["assistant.chat.generating"])).toBeInTheDocument();
    });

    it("explains errors, stops and interruptions", () => {
        const { rerender } = renderWithProviders(
            <AiMessage message={message({ status: "error", errorCode: "ai_unreachable", content: "" })} liveContent={null} onRegenerate={null} />,
        );
        expect(screen.getByRole("alert")).toHaveTextContent(en["ai.error.unreachable"]);
        rerender(<AiMessage message={message({ status: "stopped" })} liveContent={null} onRegenerate={null} />);
        expect(screen.getByText(en["assistant.message.stopped"])).toBeInTheDocument();
        rerender(<AiMessage message={message({ status: "interrupted" })} liveContent={null} onRegenerate={null} />);
        expect(screen.getByText(en["assistant.message.interrupted"])).toBeInTheDocument();
    });

    it("offers regenerate only when given a handler", async () => {
        const onRegenerate = vi.fn();
        const { user, rerender } = renderWithProviders(<AiMessage message={message()} liveContent={null} onRegenerate={onRegenerate} />);
        await user.click(screen.getByRole("button", { name: en["assistant.message.regenerate"] }));
        expect(onRegenerate).toHaveBeenCalledOnce();
        rerender(<AiMessage message={message()} liveContent={null} onRegenerate={null} />);
        expect(screen.queryByRole("button", { name: en["assistant.message.regenerate"] })).not.toBeInTheDocument();
    });

    it("copies the answer to the clipboard", async () => {
        const { user } = renderWithProviders(<AiMessage message={message({ content: "copy me" })} liveContent={null} onRegenerate={null} />);
        const writeText = vi.spyOn(navigator.clipboard, "writeText").mockResolvedValue();
        await user.click(screen.getByRole("button", { name: en["assistant.message.copy"] }));
        expect(writeText).toHaveBeenCalledWith("copy me");
    });
});

describe("AiAttachmentChip", () => {
    it("warns about truncated and missing content and can be removed", async () => {
        const onRemove = vi.fn();
        const { user, rerender } = renderWithProviders(<AiAttachmentChip kind="resource" label="notes.md" status="truncated" onRemove={onRemove} />);
        expect(screen.getByText("notes.md")).toBeInTheDocument();
        await user.click(screen.getByRole("button"));
        expect(onRemove).toHaveBeenCalledOnce();
        rerender(<AiAttachmentChip kind="resource" label="notes.md" missing />);
        expect(screen.getByText("notes.md")).toHaveClass("line-through");
    });
});

const chatDto = (id: string, title: string, updated: string, generating = false) => ({
    id,
    title,
    connection_id: "c1",
    model: "m",
    generating,
    created_at: updated,
    updated_at: updated,
});

describe("AiChatList", () => {
    it("groups chats by recency, marks the active one and flags generating chats", async () => {
        const now = new Date().toISOString();
        const old = new Date(Date.now() - 30 * 86_400_000).toISOString();
        mockFetch({ body: [chatDto("c1", "Plan sprint", now, true), chatDto("c2", "Old talk", old)] });
        renderWithProviders(<AiChatList activeChatId="c1" />);
        const first = await screen.findByRole("link", { name: /Plan sprint/ });
        expect(first).toHaveAttribute("href", "/w/ws1/assistant/c1");
        expect(first).toHaveAttribute("aria-current", "page");
        expect(within(first).getByLabelText(en["assistant.chat.generating"])).toBeInTheDocument();
        expect(screen.getByRole("link", { name: "Old talk" })).not.toHaveAttribute("aria-current");
        expect(screen.getByRole("heading", { name: en["assistant.group.today"] })).toBeInTheDocument();
        expect(screen.getByRole("heading", { name: en["assistant.group.older"] })).toBeInTheDocument();
    });

    it("shows the empty text, and the no-match text after a search", async () => {
        const calls = mockFetch({ body: [] });
        const { user } = renderWithProviders(<AiChatList activeChatId={null} />);
        expect(await screen.findByText(en["assistant.list.empty"])).toBeInTheDocument();
        await user.type(screen.getByLabelText(en["assistant.search"]), "zzz");
        expect(await screen.findByText(en["assistant.list.noMatch"])).toBeInTheDocument();
        expect(calls.at(-1)?.url).toBe("/api/ai/chats?q=zzz");
    });

    it("lets the user retry after a load error", async () => {
        mockFetch({ status: 500, body: { error: "internal" } }, { body: [chatDto("c1", "Back", new Date().toISOString())] });
        const { user } = renderWithProviders(<AiChatList activeChatId={null} />);
        await user.click(await screen.findByRole("button", { name: en["error.retry"] }));
        expect(await screen.findByRole("link", { name: "Back" })).toBeInTheDocument();
    });

    it("renames a chat through the menu", async () => {
        const calls = mockFetch({ body: [chatDto("c1", "Draft", new Date().toISOString())] }, { body: chatDto("c1", "Final", new Date().toISOString()) }, { body: [] });
        const { user } = renderWithProviders(<AiChatList activeChatId={null} />);
        await user.click(await screen.findByRole("button", { name: `${en["assistant.chat.menu"]}: Draft` }));
        await user.click(await screen.findByRole("menuitem", { name: en["assistant.chat.rename"] }));
        const input = await screen.findByLabelText(en["assistant.chat.rename.label"]);
        await user.clear(input);
        await user.type(input, "Final{Enter}");
        await waitFor(() => expect(calls.some((c) => c.init?.method === "PATCH")).toBe(true));
        const patch = calls.find((c) => c.init?.method === "PATCH");
        expect(patch?.url).toBe("/api/ai/chats/c1");
        expect(jsonBody(patch!)).toEqual({ title: "Final" });
    });

    it("deletes a chat after confirming", async () => {
        const calls = mockFetch({ body: [chatDto("c1", "Gone", new Date().toISOString())] }, { status: 204 }, { body: [] });
        const { user } = renderWithProviders(<AiChatList activeChatId={null} />);
        await user.click(await screen.findByRole("button", { name: `${en["assistant.chat.menu"]}: Gone` }));
        await user.click(await screen.findByRole("menuitem", { name: en["assistant.chat.delete"] }));
        const dialog = await screen.findByRole("dialog");
        await user.click(within(dialog).getByRole("button", { name: en["assistant.chat.delete"] }));
        await waitFor(() => expect(calls.some((c) => c.init?.method === "DELETE")).toBe(true));
        expect(calls.find((c) => c.init?.method === "DELETE")?.url).toBe("/api/ai/chats/c1");
    });
});
