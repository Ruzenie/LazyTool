import { describe, expect, it } from "vitest";

import { IPC_CHANNELS } from "../../shared/ipc";
import { KernelEvent } from "../backend/eventStream";
import { registerSystemHandlers } from "./systemHandlers";

type Handler = (event: FakeEvent) => unknown;

class FakeIpc {
  handlers = new Map<string, Handler>();
  removed: string[] = [];

  handle(channel: string, listener: Handler): void {
    if (this.handlers.has(channel)) throw new Error(`duplicate handler: ${channel}`);
    this.handlers.set(channel, listener);
  }

  removeHandler(channel: string): void {
    this.removed.push(channel);
    this.handlers.delete(channel);
  }
}

class FakeSender {
  readonly sent: Array<{ channel: string; payload: unknown }> = [];
  destroyed = false;
  private destroyedListener: (() => void) | undefined;

  constructor(readonly id: number) {}

  send(channel: string, payload: unknown): void {
    this.sent.push({ channel, payload });
  }

  isDestroyed(): boolean {
    return this.destroyed;
  }

  once(event: "destroyed", listener: () => void): void {
    if (event === "destroyed") this.destroyedListener = listener;
  }

  destroy(): void {
    this.destroyed = true;
    this.destroyedListener?.();
  }
}

type FakeEvent = {
  sender: FakeSender;
  senderFrame: { url: string } | null;
};

function event(url = "file:///app/dist/renderer/index.html", id = 7): FakeEvent {
  return { sender: new FakeSender(id), senderFrame: { url } };
}

describe("registerSystemHandlers", () => {
  it("rejects IPC calls from an unexpected frame or WebContents", async () => {
    const ipc = new FakeIpc();
    registerSystemHandlers(
      ipc,
      {
        status: "ready",
        facade: { health: async () => ({ status: "ok", kernelVersion: "0.1.0" }) },
        subscribeEvents: () => () => undefined,
      },
      {
        productionRendererURL: "file:///app/dist/renderer/index.html",
        expectedWebContentsId: () => 7,
      },
    );
    const handler = ipc.handlers.get(IPC_CHANNELS.systemHealth)!;

    await expect(Promise.resolve().then(() => handler(event("https://evil.example", 7)))).rejects.toMatchObject({
      code: "ipc.unauthorized_sender",
    });
    await expect(
      Promise.resolve().then(() => handler(event("file:///app/dist/renderer/index.html", 99))),
    ).rejects.toMatchObject({ code: "ipc.unauthorized_sender" });
  });

  it("returns schema-validated health and status to an allowed sender", async () => {
    const ipc = new FakeIpc();
    registerSystemHandlers(
      ipc,
      {
        status: "ready",
        facade: { health: async () => ({ status: "ok", kernelVersion: "0.1.0" }) },
        subscribeEvents: () => () => undefined,
      },
      {
        productionRendererURL: "file:///app/dist/renderer/index.html",
        expectedWebContentsId: () => 7,
      },
    );

    await expect(ipc.handlers.get(IPC_CHANNELS.systemHealth)!(event())).resolves.toEqual({
      status: "ok",
      kernelVersion: "0.1.0",
    });
    await expect(ipc.handlers.get(IPC_CHANNELS.kernelStatus)!(event())).resolves.toEqual({
      status: "ready",
    });
  });

  it("subscribes one renderer to validated Kernel events and cleans it up", async () => {
    const ipc = new FakeIpc();
    let publish: ((value: KernelEvent) => void) | undefined;
    let stopped = 0;
    registerSystemHandlers(
      ipc,
      {
        status: "ready",
        facade: { health: async () => ({ status: "ok", kernelVersion: "0.1.0" }) },
        subscribeEvents: (listener) => {
          publish = listener;
          return () => {
            stopped += 1;
          };
        },
      },
      {
        productionRendererURL: "file:///app/dist/renderer/index.html",
        expectedWebContentsId: () => 7,
      },
    );
    const senderEvent = event();

    await ipc.handlers.get(IPC_CHANNELS.eventsSubscribe)!(senderEvent);
    publish?.({
      event_id: "evt_1",
      run_id: null,
      type: "kernel.ready",
      payload: {},
      created_at: "2026-07-10T00:00:00Z",
    });
    await ipc.handlers.get(IPC_CHANNELS.eventsUnsubscribe)!(senderEvent);

    expect(senderEvent.sender.sent).toEqual([
      {
        channel: IPC_CHANNELS.eventsPush,
        payload: expect.objectContaining({ event_id: "evt_1" }),
      },
    ]);
    expect(stopped).toBe(1);
  });

  it("can be registered again without duplicate Electron handlers", () => {
    const ipc = new FakeIpc();
    const runtime = {
      status: "ready" as const,
      facade: { health: async () => ({ status: "ok" as const, kernelVersion: "0.1.0" }) },
      subscribeEvents: () => () => undefined,
    };
    const security = {
      productionRendererURL: "file:///app/index.html",
      expectedWebContentsId: () => 1,
    };

    registerSystemHandlers(ipc, runtime, security);
    registerSystemHandlers(ipc, runtime, security);

    expect(ipc.handlers.size).toBe(4);
    expect(ipc.removed).toHaveLength(8);
  });

  it("cleans event subscriptions when the renderer is destroyed", async () => {
    const ipc = new FakeIpc();
    let stopped = 0;
    registerSystemHandlers(
      ipc,
      {
        status: "ready",
        facade: { health: async () => ({ status: "ok", kernelVersion: "0.1.0" }) },
        subscribeEvents: () => () => {
          stopped += 1;
        },
      },
      {
        productionRendererURL: "file:///app/dist/renderer/index.html",
        expectedWebContentsId: () => 7,
      },
    );
    const senderEvent = event();

    await ipc.handlers.get(IPC_CHANNELS.eventsSubscribe)!(senderEvent);
    senderEvent.sender.destroy();

    expect(stopped).toBe(1);
  });
});
