import { describe, expect, it } from "vitest";

import { configureWindowSecurity } from "./createMainWindow";

describe("configureWindowSecurity", () => {
  it("blocks navigation outside the application renderer", () => {
    let navigationHandler: ((event: { preventDefault(): void }, url: string) => void) | undefined;
    let openHandler: (() => { action: "deny" }) | undefined;
    const window = {
      webContents: {
        on: (_event: "will-navigate", listener: typeof navigationHandler) => {
          navigationHandler = listener;
        },
        setWindowOpenHandler: (listener: typeof openHandler) => {
          openHandler = listener;
        },
      },
    };
    configureWindowSecurity(window, {
      productionRendererURL: "file:///app/renderer/index.html",
      developmentServerOrigin: "http://127.0.0.1:5173",
    });
    let blocked = false;

    navigationHandler?.({ preventDefault: () => (blocked = true) }, "https://evil.example/phish");

    expect(blocked).toBe(true);
    expect(openHandler?.()).toEqual({ action: "deny" });
  });

  it("allows the exact production file and configured development origin", () => {
    let navigationHandler: ((event: { preventDefault(): void }, url: string) => void) | undefined;
    const window = {
      webContents: {
        on: (_event: "will-navigate", listener: typeof navigationHandler) => {
          navigationHandler = listener;
        },
        setWindowOpenHandler: () => undefined,
      },
    };
    configureWindowSecurity(window, {
      productionRendererURL: "file:///app/renderer/index.html",
      developmentServerOrigin: "http://127.0.0.1:5173",
    });
    let blocked = 0;
    const event = { preventDefault: () => (blocked += 1) };

    navigationHandler?.(event, "file:///app/renderer/index.html");
    navigationHandler?.(event, "http://127.0.0.1:5173/settings");

    expect(blocked).toBe(0);
  });
});
