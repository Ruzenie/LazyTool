// Python 内核运行时组合层：创建 supervisor、client 和安全 facade。

import fs from "node:fs";
import path from "node:path";

import { BackendClient } from "../backend/client";
import { BackendFacade } from "../backend/facade";
import { KernelSupervisor } from "../backend/supervisor";

export type KernelRuntimeOptions = {
  userDataPath: string;
  pid: number;
  token: string;
  pythonExecutable: string;
};

export type KernelRuntime = {
  socketPath: string;
  supervisor: KernelSupervisor;
  facade: BackendFacade;
  waitForReady(): Promise<void>;
};

export type KernelHealthFacade = Pick<BackendFacade, "health">;
export type KernelReadyOptions = {
  attempts: number;
  delayMs: number;
};

export function createKernelRuntime(options: KernelRuntimeOptions): KernelRuntime {
  const runtimeDir = path.join(options.userDataPath, "runtime");
  const socketPath = KernelSupervisor.socketPathForRuntimeDir(runtimeDir, options.pid);
  fs.mkdirSync(runtimeDir, { recursive: true, mode: 0o700 });
  fs.rmSync(socketPath, { force: true });
  const supervisor = new KernelSupervisor({
    pythonExecutable: options.pythonExecutable,
    kernelModule: "lazytool_kernel",
    socketPath,
    token: options.token,
  });
  const client = new BackendClient({ mode: "socket", socketPath, token: options.token });
  const facade = new BackendFacade(client);
  return {
    socketPath,
    supervisor,
    facade,
    waitForReady: () => waitForKernelReady(facade),
  };
}

export async function waitForKernelReady(
  facade: KernelHealthFacade,
  options: KernelReadyOptions = { attempts: 40, delayMs: 100 },
): Promise<void> {
  let lastError: unknown;
  for (let attempt = 0; attempt < options.attempts; attempt += 1) {
    try {
      await facade.health();
      return;
    } catch (error) {
      lastError = error;
      if (options.delayMs > 0) await sleep(options.delayMs);
    }
  }
  throw new Error("Python Kernel did not become ready", { cause: lastError });
}

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}
