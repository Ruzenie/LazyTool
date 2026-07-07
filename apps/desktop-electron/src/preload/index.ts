// 安全 Renderer 桥接层：token、socket 和原始后端访问都留在 main。

import { contextBridge, ipcRenderer } from "electron";

export type LazyToolAPI = {
  system: {
    health(): Promise<{ status: "ok"; kernelVersion: string }>;
  };
};

const api: LazyToolAPI = {
  system: {
    health: () => ipcRenderer.invoke("lazytool:health"),
  },
};

contextBridge.exposeInMainWorld("lazyTool", api);

declare global {
  interface Window {
    lazyTool: LazyToolAPI;
  }
}
