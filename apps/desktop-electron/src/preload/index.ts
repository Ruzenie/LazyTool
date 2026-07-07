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
