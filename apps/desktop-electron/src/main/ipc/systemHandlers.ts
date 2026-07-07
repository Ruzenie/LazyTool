// 系统级 IPC handler 注册入口，只暴露 Renderer 需要的安全能力。

import { BackendFacade } from "../backend/facade";

export type IpcHandleRegistry = {
  handle(channel: string, listener: () => unknown): void;
};

export function registerSystemHandlers(ipc: IpcHandleRegistry, facade: Pick<BackendFacade, "health">): void {
  ipc.handle("lazytool:health", async () => facade.health());
}
