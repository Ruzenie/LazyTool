// Electron main 入口：负责窗口生命周期和 Python 内核进程监管。

import crypto from "node:crypto";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

import { app, BrowserWindow, ipcMain } from "electron";

import { BackendClient } from "./backend/client";
import { BackendFacade } from "./backend/facade";
import { KernelSupervisor } from "./backend/supervisor";

const currentFile = fileURLToPath(import.meta.url);
const currentDir = path.dirname(currentFile);

let mainWindow: BrowserWindow | undefined;
let supervisor: KernelSupervisor | undefined;

async function createWindow(): Promise<void> {
  const token = crypto.randomBytes(32).toString("hex");
  const runtimeDir = path.join(app.getPath("userData"), "runtime");
  const socketPath = KernelSupervisor.socketPathForRuntimeDir(runtimeDir, process.pid);
  supervisor = new KernelSupervisor({
    pythonExecutable: process.env.LAZYTOOL_PYTHON ?? "python3",
    kernelModule: "lazytool_kernel",
    socketPath,
    token,
  });
  supervisor.start();

  const client = new BackendClient({ mode: "socket", socketPath, token });
  const facade = new BackendFacade(client);

  ipcMain.handle("lazytool:health", async () => facade.health());

  mainWindow = new BrowserWindow({
    width: 1200,
    height: 800,
    webPreferences: {
      preload: path.join(currentDir, "../preload/index.js"),
      contextIsolation: true,
      nodeIntegration: false,
      sandbox: true,
    },
  });

  if (process.env.VITE_DEV_SERVER_URL) {
    await mainWindow.loadURL(process.env.VITE_DEV_SERVER_URL);
  } else {
    await mainWindow.loadFile(path.join(currentDir, "../../index.html"));
  }
}

app.whenReady().then(createWindow);

app.on("before-quit", () => {
  supervisor?.stop();
});

app.on("window-all-closed", () => {
  if (os.platform() !== "darwin") app.quit();
});
