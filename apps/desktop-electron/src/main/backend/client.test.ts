import { describe, expect, it } from "vitest";

import { BackendClient, BackendRequester } from "./client";

function bodyChunks(...chunks: string[]): AsyncIterable<Buffer> {
  return {
    async *[Symbol.asyncIterator]() {
      for (const chunk of chunks) yield Buffer.from(chunk);
    },
  };
}

function fakeRequester(statusCode: number, chunks: string[], seen: unknown[]): BackendRequester {
  return async (options) => {
    seen.push(options);
    return { statusCode, chunks: bodyChunks(...chunks) };
  };
}

describe("BackendClient", () => {
  it("sends bearer token and parses chunked JSON responses", async () => {
    const seen: unknown[] = [];
    const client = new BackendClient(
      { mode: "socket", socketPath: "/tmp/lazytool.sock", token: "secret-token" },
      { requester: fakeRequester(200, ['{"status":"ok",', '"kernel_version":"0.1.0"}'], seen) },
    );

    await expect(client.getJson("/api/health")).resolves.toEqual({ status: "ok", kernel_version: "0.1.0" });
    expect(seen).toMatchObject([
      {
        socketPath: "/tmp/lazytool.sock",
        path: "/api/health",
        method: "GET",
        headers: {
          Authorization: "Bearer secret-token",
          Accept: "application/json",
        },
      },
    ]);
  });

  it("raises BackendError for valid non-2xx error envelopes", async () => {
    const client = new BackendClient(
      { mode: "socket", socketPath: "/tmp/lazytool.sock", token: "wrong-token" },
      {
        requester: fakeRequester(
          401,
          ['{"error":{"code":"auth.invalid_token","message":"bad token","details":{}},"trace_id":"trace_1"}'],
          [],
        ),
      },
    );

    await expect(client.getJson("/api/health")).rejects.toMatchObject({
      code: "auth.invalid_token",
      message: "bad token",
      traceId: "trace_1",
    });
  });

  it("normalizes invalid JSON responses", async () => {
    const client = new BackendClient(
      { mode: "socket", socketPath: "/tmp/lazytool.sock", token: "secret" },
      { requester: fakeRequester(200, ["not-json"], []) },
    );

    await expect(client.getJson("/api/health")).rejects.toMatchObject({
      code: "backend.invalid_json",
    });
  });

  it("rejects responses above the configured byte limit", async () => {
    const client = new BackendClient(
      { mode: "socket", socketPath: "/tmp/lazytool.sock", token: "secret" },
      { requester: fakeRequester(200, ["12345", "67890"], []), maxResponseBytes: 8 },
    );

    await expect(client.getJson("/api/health")).rejects.toMatchObject({
      code: "backend.response_too_large",
    });
  });

  it("times out requests and aborts their transport", async () => {
    let aborted = false;
    const requester: BackendRequester = async (_options, request) => {
      request.signal.addEventListener("abort", () => {
        aborted = true;
      });
      return new Promise(() => undefined);
    };
    const client = new BackendClient(
      { mode: "socket", socketPath: "/tmp/lazytool.sock", token: "secret" },
      { requester, timeoutMs: 5 },
    );

    await expect(client.getJson("/api/health")).rejects.toMatchObject({ code: "backend.timeout" });
    expect(aborted).toBe(true);
  });

  it("honors an already-aborted caller signal", async () => {
    const controller = new AbortController();
    controller.abort();
    const client = new BackendClient(
      { mode: "socket", socketPath: "/tmp/lazytool.sock", token: "secret" },
      { requester: fakeRequester(200, ["{}"], []) },
    );

    await expect(client.getJson("/api/health", { signal: controller.signal })).rejects.toMatchObject({
      code: "backend.cancelled",
    });
  });
});
