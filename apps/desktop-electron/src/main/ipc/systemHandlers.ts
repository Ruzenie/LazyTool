// Renderer 能力的唯一 IPC 注册入口，包含来源和 schema 校验。

import { KernelEvent } from "../backend/eventStream";
import { KernelRuntimeError } from "../kernel/errors";
import {
  healthViewSchema,
  IPC_CHANNELS,
  kernelEventSchema,
  kernelStatusSchema,
} from "../../shared/ipc";

export type IpcSender = {
  id: number;
  send(channel: string, payload: unknown): void;
  isDestroyed(): boolean;
  once(event: "destroyed", listener: () => void): void;
};

export type IpcEvent = {
  sender: IpcSender;
  senderFrame: { url: string } | null;
};

export type IpcHandleRegistry = {
  handle(channel: string, listener: (event: IpcEvent) => unknown): void;
  removeHandler(channel: string): void;
};

export type SystemRuntime = {
  readonly status: string;
  readonly facade: {
    health(): Promise<unknown>;
  };
  subscribeEvents(listener: (event: KernelEvent) => void): () => void;
};

export type IpcSecurityOptions = {
  productionRendererURL: string;
  developmentServerOrigin?: string;
  expectedWebContentsId(): number | undefined;
};

export function registerSystemHandlers(
  ipc: IpcHandleRegistry,
  runtime: SystemRuntime,
  security: IpcSecurityOptions,
): void {
  const subscriptions = new Map<number, () => void>();
  const register = (channel: string, listener: (event: IpcEvent) => unknown) => {
    ipc.removeHandler(channel);
    ipc.handle(channel, (event) => {
      assertAllowedSender(event, security);
      return listener(event);
    });
  };

  register(IPC_CHANNELS.systemHealth, async () => healthViewSchema.parse(await runtime.facade.health()));
  register(IPC_CHANNELS.kernelStatus, async () => kernelStatusSchema.parse({ status: runtime.status }));
  register(IPC_CHANNELS.eventsSubscribe, async (event) => {
    subscriptions.get(event.sender.id)?.();
    const unsubscribe = runtime.subscribeEvents((kernelEvent) => {
      if (event.sender.isDestroyed()) return;
      const parsed = kernelEventSchema.safeParse(kernelEvent);
      if (parsed.success) event.sender.send(IPC_CHANNELS.eventsPush, parsed.data);
    });
    subscriptions.set(event.sender.id, unsubscribe);
    event.sender.once("destroyed", () => {
      subscriptions.get(event.sender.id)?.();
      subscriptions.delete(event.sender.id);
    });
    return { subscribed: true };
  });
  register(IPC_CHANNELS.eventsUnsubscribe, async (event) => {
    subscriptions.get(event.sender.id)?.();
    subscriptions.delete(event.sender.id);
    return { subscribed: false };
  });
}

function assertAllowedSender(event: IpcEvent, security: IpcSecurityOptions): void {
  const expectedId = security.expectedWebContentsId();
  const frameURL = event.senderFrame?.url;
  const allowedURL =
    frameURL === security.productionRendererURL ||
    (security.developmentServerOrigin !== undefined &&
      frameURL !== undefined &&
      safeOrigin(frameURL) === security.developmentServerOrigin);
  if (expectedId === undefined || event.sender.id !== expectedId || !allowedURL) {
    throw new KernelRuntimeError("ipc.unauthorized_sender", "IPC sender is not an application renderer", {
      sender_id: event.sender.id,
      frame_url: frameURL ?? null,
    });
  }
}

function safeOrigin(value: string): string | undefined {
  try {
    return new URL(value).origin;
  } catch {
    return undefined;
  }
}
