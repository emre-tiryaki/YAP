import { describe, expect, it } from "vitest";
import type { MarkdownCommand } from "../../src/util/markdown";
import { applyMarkdownCommand, markdownToPlainText } from "../../src/util/markdown";

function run(text: string, start: number, end: number, command: MarkdownCommand) {
    return applyMarkdownCommand(text, start, end, command);
}

describe("inline commands", () => {
    it("wraps the selection and keeps it selected", () => {
        expect(run("hello world", 6, 11, "bold")).toEqual({
            text: "hello **world**",
            selectionStart: 8,
            selectionEnd: 13,
        });
    });
    it("unwraps markers outside the selection", () => {
        expect(run("**word**", 2, 6, "bold")).toEqual({
            text: "word",
            selectionStart: 0,
            selectionEnd: 4,
        });
    });
    it("unwraps markers inside the selection", () => {
        expect(run("**word**", 0, 8, "bold")).toEqual({
            text: "word",
            selectionStart: 0,
            selectionEnd: 4,
        });
    });
    it.each([
        ["italic", "*"],
        ["strike", "~~"],
        ["code", "`"],
    ] as const)("%s uses %s", (command, marker) => {
        expect(run("x", 0, 1, command).text).toBe(`${marker}x${marker}`);
    });
    it("inserts an empty pair at the caret", () => {
        const edit = run("ab", 1, 1, "bold");
        expect(edit.text).toBe("a****b");
        expect(edit.selectionStart).toBe(3);
    });
});

describe("line commands", () => {
    it("toggles a heading and replaces another level", () => {
        expect(run("title", 0, 0, "h2").text).toBe("## title");
        expect(run("## title", 0, 0, "h2").text).toBe("title");
        expect(run("# title", 0, 0, "h3").text).toBe("### title");
    });
    it("toggles bullet, ordered and task lists over several lines", () => {
        expect(run("a\nb", 0, 3, "bulletList").text).toBe("- a\n- b");
        expect(run("- a\n- b", 0, 7, "bulletList").text).toBe("a\nb");
        expect(run("a\nb", 0, 3, "orderedList").text).toBe("1. a\n2. b");
        expect(run("a", 0, 0, "taskList").text).toBe("- [ ] a");
    });
    it("switches between list kinds instead of stacking", () => {
        expect(run("- a", 0, 3, "orderedList").text).toBe("1. a");
        expect(run("- [ ] a", 0, 7, "bulletList").text).toBe("- a");
    });
    it("keeps indentation", () => {
        expect(run("  a", 2, 2, "bulletList").text).toBe("  - a");
    });
    it("toggles quotes", () => {
        expect(run("a\nb", 0, 3, "quote").text).toBe("> a\n> b");
        expect(run("> a\n> b", 0, 7, "quote").text).toBe("a\nb");
    });
    it("does not include the next line when the selection ends after a newline", () => {
        expect(run("a\nb", 0, 2, "bulletList").text).toBe("- a\nb");
    });
    it("moves the caret with the prefix on a single line", () => {
        const edit = run("title", 5, 5, "h1");
        expect(edit.text).toBe("# title");
        expect(edit.selectionStart).toBe(7);
    });
});

describe("block commands", () => {
    it("inserts a code block around the selection", () => {
        const edit = run("code", 0, 4, "codeBlock");
        expect(edit.text).toBe("```\ncode\n```\n");
        expect(edit.text.slice(edit.selectionStart, edit.selectionEnd)).toBe("code");
    });
    it("starts the block on its own line", () => {
        expect(run("a", 1, 1, "codeBlock").text).toBe("a\n```\n\n```\n");
    });
    it("inserts a divider and moves the caret after it", () => {
        const edit = run("a", 1, 1, "divider");
        expect(edit.text).toBe("a\n\n---\n\n");
        expect(edit.selectionStart).toBe(edit.text.length);
    });
});

describe("markdownToPlainText", () => {
    it("strips common syntax", () => {
        const md = "# Title\n\n- [x] done **bold** and `code`\n> quote\n\n[link](http://x) ![img](y)\n---\n```js\nlet a\n```";
        expect(markdownToPlainText(md)).toBe("Title\ndone bold and code\nquote\nlink img\nlet a");
    });
    it("handles empty input", () => {
        expect(markdownToPlainText("")).toBe("");
    });
});
