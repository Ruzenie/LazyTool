// 安全 Renderer 桥接层：token、socket 和原始后端访问都留在 main。

import { contextBridge, ipcRenderer } from "electron";

import { LazyToolAPI } from "./api";
import {
  healthViewSchema,
  IPC_CHANNELS,
  kernelEventSchema,
  kernelStatusSchema,
} from "../shared/ipc";

const api: LazyToolAPI = {
  system: {
    health: async () => healthViewSchema.parse(await ipcRenderer.invoke(IPC_CHANNELS.systemHealth)),
    kernelStatus: async () =>
      kernelStatusSchema.parse(await ipcRenderer.invoke(IPC_CHANNELS.kernelStatus)),
    onKernelEvent: (listener) => {
      const handler = (_event: Electron.IpcRendererEvent, payload: unknown) => {
        const parsed = kernelEventSchema.safeParse(payload);
        if (parsed.success) listener(parsed.data);
      };
      ipcRenderer.on(IPC_CHANNELS.eventsPush, handler);
      void ipcRenderer.invoke(IPC_CHANNELS.eventsSubscribe);
      return () => {
        ipcRenderer.removeListener(IPC_CHANNELS.eventsPush, handler);
        void ipcRenderer.invoke(IPC_CHANNELS.eventsUnsubscribe);
      };
    },
  },
};

contextBridge.exposeInMainWorld("lazyTool", api);

declare global {
  interface Window {
    lazyTool: LazyToolAPI;
  }
}
