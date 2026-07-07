import { describe, expect, it } from "vitest";

import { BackendFacade } from "./facade";

describe("BackendFacade", () => {
  it("exposes health without leaking endpoint details", async () => {
    const facade = new BackendFacade({
      getJson: async <T = unknown>(path: string) => {
        expect(path).toBe("/api/health");
        return { status: "ok", kernel_version: "0.1.0" } as T;
      },
    });

    await expect(facade.health()).resolves.toEqual({ status: "ok", kernelVersion: "0.1.0" });
  });
});
