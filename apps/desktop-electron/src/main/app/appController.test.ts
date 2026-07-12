import { describe, expect, it } from "vitest";

import { DesktopAppController } from "./appController";

describe("DesktopAppController", () => {
  it("starts runtime and handlers once while recreating closed windows", async () => {
    let runtimeStarts = 0;
    let handlerRegistrations = 0;
    let windows = 0;
    let currentWindow: { destroyed: boolean } | undefined;
    const controller = new DesktopAppController({
      runtime: {
        start: async () => {
          runtimeStarts += 1;
        },
        stop: async () => undefined,
      },
      registerHandlers: () => {
        handlerRegistrations += 1;
      },
      hasUsableWindow: () => currentWindow !== undefined && !currentWindow.destroyed,
      createWindow: async () => {
        windows += 1;
        currentWindow = { destroyed: false };
      },
    });

    await controller.start();
    await controller.activate();
    currentWindow!.destroyed = true;
    await controller.activate();

    expect(runtimeStarts).toBe(1);
    expect(handlerRegistrations).toBe(1);
    expect(windows).toBe(2);
  });

  it("stops a partially started runtime when startup fails", async () => {
    let stops = 0;
    const controller = new DesktopAppController({
      runtime: {
        start: async () => {
          throw new Error("failed to start");
        },
        stop: async () => {
          stops += 1;
        },
      },
      registerHandlers: () => undefined,
      hasUsableWindow: () => false,
      createWindow: async () => undefined,
    });

    await expect(controller.start()).rejects.toThrow("failed to start");
    expect(stops).toBe(1);
  });

  it("deduplicates concurrent shutdown requests", async () => {
    let stops = 0;
    const controller = new DesktopAppController({
      runtime: {
        start: async () => undefined,
        stop: async () => {
          stops += 1;
        },
      },
      registerHandlers: () => undefined,
      hasUsableWindow: () => false,
      createWindow: async () => undefined,
    });

    await Promise.all([controller.shutdown(), controller.shutdown()]);

    expect(stops).toBe(1);
  });
});
