// Electron main 入口：组合应用生命周期，不承载业务实现。

import os from "node:os";
import path from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

import { app, BrowserWindow, dialog, ipcMain } from "electron";

import { DesktopAppController } from "./app/appController";
import { createMainWindow } from "./app/createMainWindow";
import { IpcHandleRegistry, registerSystemHandlers } from "./ipc/systemHandlers";
import { KernelRuntimeError } from "./kernel/errors";
import { KernelRuntimeController } from "./kernel/runtime";

const currentFile = fileURLToPath(import.meta.url);
const currentDir = path.dirname(currentFile);
const preloadPath = path.join(currentDir, "../preload/index.cjs");
const bundledIndexPath = path.join(currentDir, "../renderer/index.html");
const productionRendererURL = pathToFileURL(bundledIndexPath).toString();
const developmentServerURL = process.env.VITE_DEV_SERVER_URL;

let mainWindow: BrowserWindow | undefined;
let controller: DesktopAppController | undefined;
let quitAfterShutdown = false;

async function bootstrap(): Promise<void> {
  const runtime = new KernelRuntimeController({
    userDataPath: app.getPath("userData"),
    resourcesPath: process.resourcesPath,
    platform: process.platform,
    arch: process.arch,
    isPackaged: app.isPackaged,
    ...(process.env.LAZYTOOL_KERNEL_EXECUTABLE === undefined
      ? {}
      : { developmentExecutable: process.env.LAZYTOOL_KERNEL_EXECUTABLE }),
  });

  controller = new DesktopAppController({
    runtime,
    registerHandlers: () =>
      registerSystemHandlers(ipcMain as unknown as IpcHandleRegistry, runtime, {
        productionRendererURL,
        expectedWebContentsId: () => mainWindow?.webContents.id,
        ...(developmentServerURL === undefined
          ? {}
          : { developmentServerOrigin: new URL(developmentServerURL).origin }),
      }),
    hasUsableWindow: () => mainWindow !== undefined && !mainWindow.isDestroyed(),
    createWindow: async () => {
      mainWindow = await createMainWindow({
        preloadPath,
        bundledIndexPath,
        ...(developmentServerURL === undefined ? {} : { devServerURL: developmentServerURL }),
      });
      mainWindow.on("closed", () => {
        mainWindow = undefined;
      });
    },
  });

  await controller.start();
}

function reportStartupFailure(error: unknown): void {
  const title = "LazyTool Kernel failed to start";
  const message = formatStartupError(error);
  dialog.showErrorBox(title, message);
  quitAfterShutdown = true;
  void controller?.shutdown().finally(() => app.quit());
  if (!controller) app.quit();
}

function formatStartupError(error: unknown): string {
  if (error instanceof KernelRuntimeError) {
    return [
      `${error.code}: ${error.message}`,
      error.details.executable ? `Executable: ${String(error.details.executable)}` : "",
      error.details.stderr ? `\nKernel stderr:\n${String(error.details.stderr)}` : "",
      `Trace: ${error.traceId}`,
    ]
      .filter(Boolean)
      .join("\n");
  }
  return error instanceof Error ? error.stack ?? error.message : String(error);
}

app.whenReady().then(bootstrap).catch(reportStartupFailure);

app.on("activate", () => {
  void controller?.activate().catch(reportStartupFailure);
});

app.on("before-quit", (event) => {
  if (quitAfterShutdown || !controller) return;
  event.preventDefault();
  void controller.shutdown().finally(() => {
    quitAfterShutdown = true;
    app.quit();
  });
});

app.on("window-all-closed", () => {
  if (os.platform() !== "darwin") app.quit();
});
