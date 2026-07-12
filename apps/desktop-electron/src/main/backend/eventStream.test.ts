import { describe, expect, it } from "vitest";

import { EventStreamClient, EventStreamRequester, KernelEvent } from "./eventStream";

function chunks(...values: string[]): AsyncIterable<Buffer> {
  return {
    async *[Symbol.asyncIterator]() {
      for (const value of values) yield Buffer.from(value);
    },
  };
}

function event(id: string, type = "kernel.event"): KernelEvent {
  return {
    event_id: id,
    run_id: null,
    type,
    payload: {},
    created_at: "2026-07-10T00:00:00Z",
  };
}

describe("EventStreamClient", () => {
  it("parses NDJSON split across arbitrary chunks", async () => {
    const first = JSON.stringify(event("evt_1"));
    const second = JSON.stringify(event("evt_2"));
    const requester: EventStreamRequester = async () => ({
      statusCode: 200,
      chunks: chunks(first.slice(0, 15), `${first.slice(15)}\n${second}\n`),
    });
    const client = new EventStreamClient(
      { mode: "socket", socketPath: "/tmp/kernel.sock", token: "secret" },
      { requester },
    );
    const seen: KernelEvent[] = [];

    const lastEventId = await client.streamOnce((value) => seen.push(value));

    expect(seen.map((value) => value.event_id)).toEqual(["evt_1", "evt_2"]);
    expect(lastEventId).toBe("evt_2");
  });

  it("includes the last event id when resuming", async () => {
    let path = "";
    const requester: EventStreamRequester = async (options) => {
      path = String(options.path);
      return { statusCode: 200, chunks: chunks() };
    };
    const client = new EventStreamClient(
      { mode: "socket", socketPath: "/tmp/kernel.sock", token: "secret" },
      { requester },
    );

    await client.streamOnce(() => undefined, { afterEventId: "evt a/b" });

    expect(path).toBe("/api/events?after_event_id=evt%20a%2Fb");
  });

  it("rejects malformed and oversized NDJSON lines", async () => {
    const malformed = new EventStreamClient(
      { mode: "socket", socketPath: "/tmp/kernel.sock", token: "secret" },
      { requester: async () => ({ statusCode: 200, chunks: chunks("not-json\n") }) },
    );
    const oversized = new EventStreamClient(
      { mode: "socket", socketPath: "/tmp/kernel.sock", token: "secret" },
      {
        requester: async () => ({ statusCode: 200, chunks: chunks("123456789\n") }),
        maxLineBytes: 8,
      },
    );

    await expect(malformed.streamOnce(() => undefined)).rejects.toMatchObject({
      code: "backend.stream_invalid_event",
    });
    await expect(oversized.streamOnce(() => undefined)).rejects.toMatchObject({
      code: "backend.stream_line_too_large",
    });
  });

  it("reconnects with the last received event id and stops on cancellation", async () => {
    const paths: string[] = [];
    let attempt = 0;
    const requester: EventStreamRequester = async (options) => {
      paths.push(String(options.path));
      attempt += 1;
      if (attempt === 1) {
        return { statusCode: 200, chunks: chunks(`${JSON.stringify(event("evt_1"))}\n`) };
      }
      return { statusCode: 200, chunks: chunks(`${JSON.stringify(event("evt_2"))}\n`) };
    };
    const controller = new AbortController();
    const seen: string[] = [];
    const client = new EventStreamClient(
      { mode: "socket", socketPath: "/tmp/kernel.sock", token: "secret" },
      { requester, reconnectAttempts: 2, reconnectBaseMs: 0 },
    );

    await client.subscribe(
      (value) => {
        seen.push(value.event_id);
        if (value.event_id === "evt_2") controller.abort();
      },
      { signal: controller.signal },
    );

    expect(seen).toEqual(["evt_1", "evt_2"]);
    expect(paths).toEqual(["/api/events", "/api/events?after_event_id=evt_1"]);
  });
});
