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

type Route = Reply | ((init: RequestInit | undefined) => Reply);

// Replaces global fetch with replies by "METHOD /path" (query string ignored).
// Unlisted requests get 404. Calls are recorded like in mockFetch.
export function routeFetch(routes: Record<string, Route>) {
  const calls: FetchCall[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url: string, init?: RequestInit) => {
      calls.push({ url, init });
      const route = routes[`${init?.method ?? "GET"} ${url.split("?")[0]}`];
      if (!route)
        return new Response(JSON.stringify({ error: "not_found" }), {
          status: 404,
        });
      const reply = typeof route === "function" ? route(init) : route;
      const status = reply.status ?? 200;
      if (status === 204) return new Response(null, { status });
      return new Response(JSON.stringify(reply.body ?? {}), { status });
    }),
  );
  return calls;
}
