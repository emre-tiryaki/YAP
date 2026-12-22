import { describe, expect, it } from "vitest";
import { codeLanguage } from "../../src/util/codeLanguage";

describe("codeLanguage", () => {
    it.each([
        ["main.go", "go"],
        ["App.TSX", "typescript"],
        ["index.html", "xml"],
        ["config.yml", "yaml"],
        ["a.b.c.json", "json"],
        ["Dockerfile", "dockerfile"],
        ["MAKEFILE", "makefile"],
        [".bashrc", "bash"],
        [".gitignore", "ini"],
    ])("%s is %s", (name, language) => {
        expect(codeLanguage(name)).toBe(language);
    });

    it.each(["notes.txt", "LICENSE", "archive.unknown", ""])("%j is not code", (name) => {
        expect(codeLanguage(name)).toBeNull();
    });
});
