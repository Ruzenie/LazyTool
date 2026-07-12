// 主窗口创建入口，隔离 BrowserWindow 配置和页面加载策略。

import path from "node:path";
import { pathToFileURL } from "node:url";

import { BrowserWindow } from "electron";

export type MainWindowOptions = {
  preloadPath: string;
  bundledIndexPath: string;
  devServerURL?: string | undefined;
};

export type WindowSecurityOptions = {
  productionRendererURL: string;
  developmentServerOrigin?: string;
};

export type WindowSecurityTarget = {
  webContents: {
    on(
      event: "will-navigate",
      listener: (event: { preventDefault(): void }, url: string) => void,
    ): unknown;
    setWindowOpenHandler(listener: () => { action: "deny" }): unknown;
  };
};

export async function createMainWindow(options: MainWindowOptions): Promise<BrowserWindow> {
  const window = new BrowserWindow({
    width: 1200,
    height: 800,
    webPreferences: {
      preload: options.preloadPath,
      contextIsolation: true,
      nodeIntegration: false,
      sandbox: true,
    },
  });

  const productionRendererURL = pathToFileURL(path.normalize(options.bundledIndexPath)).toString();
  configureWindowSecurity(window as unknown as WindowSecurityTarget, {
    productionRendererURL,
    ...(options.devServerURL === undefined
      ? {}
      : { developmentServerOrigin: new URL(options.devServerURL).origin }),
  });

  if (options.devServerURL) {
    await window.loadURL(options.devServerURL);
  } else {
    await window.loadFile(path.normalize(options.bundledIndexPath));
  }

  return window;
}

export function configureWindowSecurity(
  window: WindowSecurityTarget,
  options: WindowSecurityOptions,
): void {
  window.webContents.on("will-navigate", (event, url) => {
    if (!isAllowedRendererURL(url, options)) event.preventDefault();
  });
  window.webContents.setWindowOpenHandler(() => ({ action: "deny" }));
}

function isAllowedRendererURL(url: string, options: WindowSecurityOptions): boolean {
  if (url === options.productionRendererURL) return true;
  if (options.developmentServerOrigin === undefined) return false;
  try {
    return new URL(url).origin === options.developmentServerOrigin;
  } catch {
    return false;
  }
}
