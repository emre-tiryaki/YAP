import { vi } from "vitest";

export type FetchCall = { url: string; init: RequestInit | undefined };

type Reply = { status?: number; body?: unknown; text?: string; raw?: Response };

// Replaces global fetch. Replies are used in order; the last one repeats.
export function mockFetch(...replies: Reply[]) {
    const calls: FetchCall[] = [];
    let index = 0;
    vi.stubGlobal(
        "fetch",
        vi.fn(async (url: string, init?: RequestInit) => {
            calls.push({ url, init });
            const reply = replies[Math.min(index++, replies.length - 1)];
            if (reply.raw) return reply.raw;
            const status = reply.status ?? 200;
            if (status === 204) return new Response(null, { status });
            const body = reply.text ?? JSON.stringify(reply.body ?? {});
            return new Response(body, { status });
        }),
    );
    return calls;
}

export function jsonBody(call: FetchCall): unknown {
    return JSON.parse(String(call.init?.body));
}
