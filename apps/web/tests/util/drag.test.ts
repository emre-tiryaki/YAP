import type { DragEvent } from "react";
import { describe, expect, it } from "vitest";
import { makeResource } from "../support/fixtures";
import { hasPinDrag, PIN_DRAG, readPinDrag, resourcePin, setPinDragData } from "../../src/util/pinDrag";
import { isDropAccepted, readDrop, startResourceDrag } from "../../src/util/resourceDrag";

class FakeTransfer {
    data = new Map<string, string>();
    effectAllowed = "uninitialized";
    files: File[] = [];
    get types() {
        return [...this.data.keys(), ...(this.files.length ? ["Files"] : [])];
    }
    setData(type: string, value: string) {
        this.data.set(type, value);
    }
    getData(type: string) {
        return this.data.get(type) ?? "";
    }
}

function drag(transfer = new FakeTransfer()) {
    return { event: { dataTransfer: transfer } as unknown as DragEvent, transfer };
}

describe("pin drag", () => {
    const pin = resourcePin("ws1", makeResource({ id: "r1", name: "a.txt" }));

    it("builds a resource pin", () => {
        expect(pin).toEqual({ kind: "resource", id: "r1", label: "a.txt", href: "/w/ws1/resources/r1" });
    });
    it("round-trips and sets a copy effect", () => {
        const { event, transfer } = drag();
        setPinDragData(event, pin);
        expect(transfer.effectAllowed).toBe("copyLink");
        expect(hasPinDrag(event)).toBe(true);
        expect(readPinDrag(event)).toEqual(pin);
    });
    it("keeps an effect another source allowed", () => {
        const transfer = new FakeTransfer();
        transfer.effectAllowed = "move";
        setPinDragData(drag(transfer).event, pin);
        expect(transfer.effectAllowed).toBe("move");
    });
    it("ignores missing, malformed and foreign data", () => {
        expect(readPinDrag(drag().event)).toBeNull();
        const bad = drag();
        bad.transfer.setData(PIN_DRAG, "{nope");
        expect(readPinDrag(bad.event)).toBeNull();
        const foreign = drag();
        foreign.transfer.setData(PIN_DRAG, JSON.stringify({ kind: "x" }));
        expect(readPinDrag(foreign.event)).toBeNull();
        expect(hasPinDrag({ dataTransfer: null })).toBe(false);
    });
});

describe("resource drag", () => {
    it("round-trips resource ids", () => {
        const { event, transfer } = drag();
        startResourceDrag(event, ["a", "b"]);
        expect(transfer.effectAllowed).toBe("copyMove");
        expect(isDropAccepted(event)).toBe(true);
        expect(readDrop(event)).toEqual({ kind: "resources", ids: ["a", "b"] });
    });
    it("rejects unrelated drags", () => {
        const { event, transfer } = drag();
        transfer.setData("text/plain", "x");
        expect(isDropAccepted(event)).toBe(false);
        expect(readDrop(event)).toBeNull();
    });
    it("returns null for malformed ids", () => {
        const { event, transfer } = drag();
        transfer.setData("application/x-yap-resources", "{nope");
        expect(readDrop(event)).toBeNull();
        transfer.setData("application/x-yap-resources", JSON.stringify([1, 2]));
        expect(readDrop(event)).toEqual(null);
    });
    it("accepts dropped files and skips dropped folders", () => {
        const { event, transfer } = drag();
        const file = new File(["x"], "a.txt", { type: "text/plain" });
        const folder = new File([], "dir", { type: "" });
        transfer.files = [file, folder];
        expect(isDropAccepted(event)).toBe(true);
        expect(readDrop(event)).toEqual({ kind: "files", files: [file] });
        transfer.files = [folder];
        expect(readDrop(event)).toBeNull();
    });
});
