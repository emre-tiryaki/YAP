import { describe, expect, it } from "vitest";
import type { AiChat } from "../../src/types/ai";
import { groupAiChats } from "../../src/util/aiChatGroups";

const now = new Date(2026, 5, 15, 12);
const chat = (id: string, updatedAt: Date): AiChat => ({
    id,
    title: id,
    connectionId: null,
    model: "",
    generating: false,
    createdAt: updatedAt,
    updatedAt,
});

describe("groupAiChats", () => {
    it("buckets by last use and drops empty groups", () => {
        const groups = groupAiChats(
            [
                chat("today", new Date(2026, 5, 15, 0, 0)),
                chat("yesterday", new Date(2026, 5, 14, 23, 59)),
                chat("week", new Date(2026, 5, 9, 0, 0)),
                chat("older", new Date(2026, 5, 7, 23, 59)),
            ],
            now,
        );
        expect(groups.map((g) => [g.titleKey, g.chats.map((c) => c.id)])).toEqual([
            ["assistant.group.today", ["today"]],
            ["assistant.group.yesterday", ["yesterday"]],
            ["assistant.group.week", ["week"]],
            ["assistant.group.older", ["older"]],
        ]);
    });
    it("leaves out empty groups and keeps input order", () => {
        const groups = groupAiChats([chat("b", new Date(2026, 5, 15, 11)), chat("a", new Date(2026, 5, 15, 10))], now);
        expect(groups).toHaveLength(1);
        expect(groups[0].chats.map((c) => c.id)).toEqual(["b", "a"]);
    });
    it("returns no groups for no chats", () => {
        expect(groupAiChats([], now)).toEqual([]);
    });
});
