// Python 内核运行时组合层：创建 supervisor、client 和安全 facade。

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
};

export function createKernelRuntime(options: KernelRuntimeOptions): KernelRuntime {
  const runtimeDir = path.join(options.userDataPath, "runtime");
  const socketPath = KernelSupervisor.socketPathForRuntimeDir(runtimeDir, options.pid);
  const supervisor = new KernelSupervisor({
    pythonExecutable: options.pythonExecutable,
    kernelModule: "lazytool_kernel",
    socketPath,
    token: options.token,
  });
  const client = new BackendClient({ mode: "socket", socketPath, token: options.token });
  return {
    socketPath,
    supervisor,
    facade: new BackendFacade(client),
  };
}
