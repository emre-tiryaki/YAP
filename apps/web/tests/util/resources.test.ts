import { describe, expect, it } from "vitest";
import { makeResource } from "../support/fixtures";
import {
    childrenOf,
    compareResources,
    fileCategory,
    formatSize,
    indexResources,
    isInside,
    nameTaken,
    pathTo,
} from "../../src/util/resources";

const folder = (id: string, name: string, parentId: string | null = null) =>
    makeResource({ id, name, parentId, kind: "folder", mimeType: "", isText: false });
const file = (id: string, name: string, parentId: string | null = null, extra = {}) =>
    makeResource({ id, name, parentId, ...extra });

describe("compareResources", () => {
    it("puts folders first", () => {
        expect(compareResources(folder("1", "z"), file("2", "a"))).toBeLessThan(0);
        expect(compareResources(file("2", "a"), folder("1", "z"))).toBeGreaterThan(0);
    });
    it("sorts names naturally and case-insensitively", () => {
        const names = [file("1", "file 10"), file("2", "File 2"), file("3", "a")]
            .sort((a, b) => compareResources(a, b))
            .map((r) => r.name);
        expect(names).toEqual(["a", "File 2", "file 10"]);
    });
    it("sorts by size and date, ties by name, and can reverse", () => {
        const a = file("1", "a", null, { size: 5, updatedAt: new Date(2) });
        const b = file("2", "b", null, { size: 5, updatedAt: new Date(1) });
        const c = file("3", "c", null, { size: 1, updatedAt: new Date(3) });
        const sort = (key: "size" | "updatedAt", desc = false) =>
            [a, b, c].sort((x, y) => compareResources(x, y, key, desc)).map((r) => r.id);
        expect(sort("size")).toEqual(["3", "1", "2"]);
        expect(sort("size", true)).toEqual(["2", "1", "3"]);
        expect(sort("updatedAt")).toEqual(["2", "1", "3"]);
    });
});

describe("tree helpers", () => {
    const index = indexResources([
        file("f2", "b.txt", "d1"),
        folder("d1", "docs"),
        folder("d2", "inner", "d1"),
        file("f1", "a.txt", "d1"),
        file("root", "top.txt"),
    ]);

    it("indexes children sorted, folders first", () => {
        expect(childrenOf(index, "d1").map((r) => r.id)).toEqual(["d2", "f1", "f2"]);
        expect(childrenOf(index, null).map((r) => r.id)).toEqual(["d1", "root"]);
        expect(childrenOf(index, "nope")).toEqual([]);
    });
    it("builds the path from the top down", () => {
        expect(pathTo(index, "d2").map((r) => r.id)).toEqual(["d1", "d2"]);
        expect(pathTo(index, null)).toEqual([]);
        expect(pathTo(index, "missing")).toEqual([]);
    });
    it("tells whether an item is inside a folder", () => {
        expect(isInside(index, "d2", "d1")).toBe(true);
        expect(isInside(index, "d1", "d1")).toBe(true);
        expect(isInside(index, "d1", "d2")).toBe(false);
        expect(isInside(index, null, "d1")).toBe(false);
    });
    it("finds a taken name ignoring case and the excepted item", () => {
        expect(nameTaken(index, "d1", "A.TXT")?.id).toBe("f1");
        expect(nameTaken(index, "d1", " a.txt ")?.id).toBe("f1");
        expect(nameTaken(index, "d1", "a.txt", "f1")).toBeUndefined();
        expect(nameTaken(index, "d1", "missing")).toBeUndefined();
    });
});

describe("formatSize", () => {
    it.each([
        [0, "0 B"],
        [1023, "1023 B"],
        [1024, "1.0 KB"],
        [1536, "1.5 KB"],
        [10 * 1024, "10 KB"],
        [5 * 1024 * 1024, "5.0 MB"],
        [3 * 1024 ** 3, "3.0 GB"],
        [5000 * 1024 ** 3, "5000 GB"],
    ])("%i bytes is %s", (bytes, expected) => {
        expect(formatSize(bytes)).toBe(expected);
    });
});

describe("fileCategory", () => {
    const look = (name: string, mimeType: string, isText = false) =>
        fileCategory({ kind: "file", name, mimeType, isText });

    it("recognises each category", () => {
        expect(fileCategory({ kind: "folder", name: "x", mimeType: "", isText: false })).toBe("folder");
        expect(look("a.png", "image/png")).toBe("image");
        expect(look("a.pdf", "application/pdf")).toBe("pdf");
        expect(look("a.mp3", "audio/mpeg")).toBe("audio");
        expect(look("a.mp4", "video/mp4")).toBe("video");
        expect(look("a.txt", "text/plain", true)).toBe("text");
        expect(look("a.bin", "application/octet-stream")).toBe("other");
    });
    it("treats markdown by extension or mime, but only when it is text", () => {
        expect(look("README.MD", "text/plain", true)).toBe("markdown");
        expect(look("a", "text/markdown", true)).toBe("markdown");
        expect(look("a.md", "text/plain", false)).toBe("other");
    });
});
