// 启停 Python 内核，并避免把鉴权 token 暴露在命令行参数中。

import { ChildProcessWithoutNullStreams, spawn } from "node:child_process";
import path from "node:path";

export type SpawnSpec = {
  command: string;
  args: string[];
  env: NodeJS.ProcessEnv;
};

export type KernelSupervisorOptions = {
  pythonExecutable: string;
  kernelModule: string;
  socketPath: string;
  token: string;
};

export class KernelSupervisor {
  private child: ChildProcessWithoutNullStreams | undefined;

  constructor(private readonly options: KernelSupervisorOptions) {}

  static socketPathForRuntimeDir(runtimeDir: string, pid: number): string {
    return path.join(runtimeDir, `lazytool-${pid}.sock`);
  }

  buildSpawnSpec(): SpawnSpec {
    return {
      command: this.options.pythonExecutable,
      args: ["-m", this.options.kernelModule, "--listen", "ipc", "--socket", this.options.socketPath],
      env: {
        ...process.env,
        LAZYTOOL_INTERNAL_TOKEN: this.options.token,
      },
    };
  }

  start(): ChildProcessWithoutNullStreams {
    if (this.child) return this.child;
    const spec = this.buildSpawnSpec();
    this.child = spawn(spec.command, spec.args, {
      env: spec.env,
      stdio: "pipe",
    });
    return this.child;
  }

  stop(): void {
    if (!this.child) return;
    this.child.kill("SIGTERM");
    this.child = undefined;
  }
}
