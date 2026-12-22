import { afterEach, describe, expect, it, vi } from "vitest";
import type { AiStreamHandlers } from "../../src/types/ai";
import { ApiError, streamAiChat } from "../../src/api/client";

afterEach(() => vi.unstubAllGlobals());

function streamOf(chunks: string[]): Response {
    const encoder = new TextEncoder();
    const body = new ReadableStream<Uint8Array>({
        start(controller) {
            for (const chunk of chunks) controller.enqueue(encoder.encode(chunk));
            controller.close();
        },
    });
    return new Response(body, { status: 200 });
}

function handlers() {
    const events: unknown[][] = [];
    const h: AiStreamHandlers = {
        onSnapshot: (id, content) => events.push(["snapshot", id, content]),
        onDelta: (text) => events.push(["delta", text]),
        onDone: (id, status) => events.push(["done", id, status]),
    };
    return { h, events };
}

function stub(response: Response) {
    vi.stubGlobal("fetch", vi.fn(async () => response));
}

const signal = () => new AbortController().signal;

describe("streamAiChat", () => {
    it("dispatches snapshot, delta and done events in order", async () => {
        stub(
            streamOf([
                'event: snapshot\ndata: {"message_id":"m1","content":"He"}\n\n',
                'event: delta\ndata: {"text":"llo"}\n\n',
                'event: done\ndata: {"message_id":"m1","status":"complete"}\n\n',
            ]),
        );
        const { h, events } = handlers();
        await streamAiChat("c1", h, signal());
        expect(events).toEqual([
            ["snapshot", "m1", "He"],
            ["delta", "llo"],
            ["done", "m1", "complete"],
        ]);
    });

    it("reassembles events split across chunks, even mid-character", async () => {
        const full = 'event: delta\ndata: {"text":"héllo"}\n\n';
        const bytes = new TextEncoder().encode(full);
        const cut = full.indexOf("é") + 1; // between the two bytes of é
        const body = new ReadableStream<Uint8Array>({
            start(controller) {
                controller.enqueue(bytes.slice(0, cut));
                controller.enqueue(bytes.slice(cut));
                controller.close();
            },
        });
        stub(new Response(body, { status: 200 }));
        const { h, events } = handlers();
        await streamAiChat("c1", h, signal());
        expect(events).toEqual([["delta", "héllo"]]);
    });

    it("ignores pings and unknown events", async () => {
        stub(streamOf([": ping\n\n", 'event: other\ndata: {"x":1}\n\n', 'event: delta\ndata: {"text":"a"}\n\n']));
        const { h, events } = handlers();
        await streamAiChat("c1", h, signal());
        expect(events).toEqual([["delta", "a"]]);
    });

    it("uses empty strings for missing or mistyped fields", async () => {
        stub(streamOf(['event: delta\ndata: {"text":5}\n\n']));
        const { h, events } = handlers();
        await streamAiChat("c1", h, signal());
        expect(events).toEqual([["delta", ""]]);
    });

    it("resolves quietly on 204 (nothing is being written)", async () => {
        stub(new Response(null, { status: 204 }));
        const { h, events } = handlers();
        await expect(streamAiChat("c1", h, signal())).resolves.toBeUndefined();
        expect(events).toEqual([]);
    });

    it("throws ApiError with the backend's code on failure", async () => {
        stub(new Response(JSON.stringify({ error: "not_found" }), { status: 404 }));
        const { h } = handlers();
        const error = await streamAiChat("c1", h, signal()).catch((e: unknown) => e);
        expect(error).toBeInstanceOf(ApiError);
        expect(error).toMatchObject({ status: 404, message: "not_found" });
    });

    it("passes the abort signal to fetch", async () => {
        const fetchMock = vi.fn(async () => new Response(null, { status: 204 }));
        vi.stubGlobal("fetch", fetchMock);
        const controller = new AbortController();
        await streamAiChat("c1", handlers().h, controller.signal);
        expect(fetchMock).toHaveBeenCalledWith("/api/ai/chats/c1/stream", { signal: controller.signal });
    });
});
