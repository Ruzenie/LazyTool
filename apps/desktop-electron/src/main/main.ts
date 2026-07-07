// Electron main 入口：只负责组合生命周期，不承载业务实现。

import crypto from "node:crypto";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

import { app, BrowserWindow, ipcMain } from "electron";

import { createMainWindow } from "./app/createMainWindow";
import { registerSystemHandlers } from "./ipc/systemHandlers";
import { createKernelRuntime, KernelRuntime } from "./kernel/runtime";

const currentFile = fileURLToPath(import.meta.url);
const currentDir = path.dirname(currentFile);

let mainWindow: BrowserWindow | undefined;
let runtime: KernelRuntime | undefined;

async function createWindow(): Promise<void> {
  const token = crypto.randomBytes(32).toString("hex");
  runtime = createKernelRuntime({
    userDataPath: app.getPath("userData"),
    pid: process.pid,
    token,
    pythonExecutable: process.env.LAZYTOOL_PYTHON ?? "python3",
  });
  runtime.supervisor.start();
  await runtime.waitForReady();
  registerSystemHandlers(ipcMain, runtime.facade);

  mainWindow = await createMainWindow({
    preloadPath: path.join(currentDir, "../preload/index.js"),
    bundledIndexPath: path.join(currentDir, "../renderer/index.html"),
    devServerURL: process.env.VITE_DEV_SERVER_URL,
  });
}

app.whenReady().then(createWindow);

app.on("before-quit", () => {
  runtime?.supervisor.stop();
});

app.on("window-all-closed", () => {
  if (os.platform() !== "darwin") app.quit();
});
