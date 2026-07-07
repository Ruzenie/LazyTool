import { describe, expect, it } from "vitest";

import { BackendClient } from "./client";
import { BackendRequester } from "./client";

function fakeRequester(statusCode: number, body: unknown, seen: unknown[]): BackendRequester {
  return async (options) => {
    seen.push(options);
    return { statusCode, body: JSON.stringify(body) };
  };
}

describe("BackendClient", () => {
  it("sends bearer token and parses JSON responses", async () => {
    const seen: unknown[] = [];
    const client = new BackendClient(
      { mode: "socket", socketPath: "/tmp/lazytool.sock", token: "secret-token" },
      fakeRequester(200, { status: "ok", kernel_version: "0.1.0" }, seen),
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

  it("raises BackendError for non-2xx responses", async () => {
    const seen: unknown[] = [];
    const client = new BackendClient(
      { mode: "socket", socketPath: "/tmp/lazytool.sock", token: "wrong-token" },
      fakeRequester(401, { error: { code: "auth.invalid_token", message: "bad token", details: {} }, trace_id: "trace_1" }, seen),
    );
    await expect(client.getJson("/api/health")).rejects.toMatchObject({
      code: "auth.invalid_token",
      message: "bad token",
      traceId: "trace_1",
    });
  });
});
