// 主窗口创建入口，隔离 BrowserWindow 配置和页面加载策略。

import path from "node:path";

import { BrowserWindow } from "electron";

export type MainWindowOptions = {
  preloadPath: string;
  bundledIndexPath: string;
  devServerURL?: string | undefined;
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

  if (options.devServerURL) {
    await window.loadURL(options.devServerURL);
  } else {
    await window.loadFile(path.normalize(options.bundledIndexPath));
  }

  return window;
}
