import { describe, expect, it } from "vitest";

import { registerSystemHandlers } from "./systemHandlers";

describe("registerSystemHandlers", () => {
  it("registers health handler through a named IPC channel", async () => {
    const handlers = new Map<string, () => unknown>();
    registerSystemHandlers(
      {
        handle(channel, listener) {
          handlers.set(channel, listener);
        },
      },
      {
        health: async () => ({ status: "ok", kernelVersion: "0.1.0" }),
      },
    );

    expect(handlers.has("lazytool:health")).toBe(true);
    await expect(handlers.get("lazytool:health")?.()).resolves.toEqual({ status: "ok", kernelVersion: "0.1.0" });
  });
});
