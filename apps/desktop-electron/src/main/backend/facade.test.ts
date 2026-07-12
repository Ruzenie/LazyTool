import { describe, expect, it } from "vitest";

import { BackendFacade } from "./facade";

describe("BackendFacade", () => {
  it("exposes health without leaking endpoint details", async () => {
    const facade = new BackendFacade({
      getJson: async <T = unknown>(path: string) => {
        expect(path).toBe("/api/health");
        return { status: "ok", kernel_version: "0.1.0" } as T;
      },
      requestJson: async <T>() => ({ status: "stopping" }) as T,
    });

    await expect(facade.health()).resolves.toEqual({ status: "ok", kernelVersion: "0.1.0" });
  });

  it("requests graceful Kernel shutdown through the authenticated client", async () => {
    const seen: Array<{ method: string; path: string }> = [];
    const facade = new BackendFacade({
      getJson: async <T>() => ({ status: "ok", kernel_version: "0.1.0" }) as T,
      requestJson: async <T>(method: string, path: string) => {
        seen.push({ method, path });
        return { status: "stopping" } as T;
      },
    });

    await expect(facade.shutdown()).resolves.toEqual({ status: "stopping" });
    expect(seen).toEqual([{ method: "POST", path: "/api/system/shutdown" }]);
  });
});
