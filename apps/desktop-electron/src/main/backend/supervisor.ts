// Kernel sidecar 进程状态机、日志排水和可靠停止。

import { spawn } from "node:child_process";

import { KernelRuntimeError } from "../kernel/errors";

export type SpawnSpec = {
  command: string;
  args: string[];
  env: NodeJS.ProcessEnv;
};

export type ManagedChildProcess = {
  readonly stdout: NodeJS.ReadableStream;
  readonly stderr: NodeJS.ReadableStream;
  readonly pid?: number;
  readonly exitCode: number | null;
  readonly signalCode: NodeJS.Signals | null;
  on(event: "spawn", listener: () => void): ManagedChildProcess;
  on(event: "error", listener: (error: Error) => void): ManagedChildProcess;
  on(
    event: "exit",
    listener: (code: number | null, signal: NodeJS.Signals | null) => void,
  ): ManagedChildProcess;
  kill(signal?: NodeJS.Signals): boolean;
};

export type SpawnKernel = (
  command: string,
  args: string[],
  options: { env: NodeJS.ProcessEnv; stdio: "pipe" },
) => ManagedChildProcess;

export type KernelSupervisorState = "idle" | "starting" | "ready" | "stopping" | "stopped" | "failed";

export type KernelSupervisorOptions = {
  executable: string;
  args: string[];
  token: string;
  spawnKernel?: SpawnKernel;
  logLimitBytes?: number;
  stopGraceMs?: number;
};

type ExitResult = { code: number | null; signal: NodeJS.Signals | null };

export class KernelSupervisor {
  private child: ManagedChildProcess | undefined;
  private readonly spawnKernel: SpawnKernel;
  private readonly logLimitBytes: number;
  private readonly stopGraceMs: number;
  private stdoutBuffer: Buffer<ArrayBufferLike> = Buffer.alloc(0);
  private stderrBuffer: Buffer<ArrayBufferLike> = Buffer.alloc(0);
  private hasExited = false;
  private exitResult: ExitResult | undefined;
  private exitWaiters = new Set<(result: ExitResult) => void>();
  private resolveFailure!: (error: KernelRuntimeError) => void;
  private failurePromise = new Promise<KernelRuntimeError>((resolve) => {
    this.resolveFailure = resolve;
  });

  state: KernelSupervisorState = "idle";

  constructor(private readonly options: KernelSupervisorOptions) {
    this.spawnKernel = options.spawnKernel ?? defaultSpawn;
    this.logLimitBytes = options.logLimitBytes ?? 64 * 1024;
    this.stopGraceMs = options.stopGraceMs ?? 3_000;
  }

  get logs(): { stdout: string; stderr: string } {
    return {
      stdout: this.stdoutBuffer.toString("utf8"),
      stderr: this.stderrBuffer.toString("utf8"),
    };
  }

  get pid(): number | undefined {
    return this.child?.pid;
  }

  buildSpawnSpec(): SpawnSpec {
    return {
      command: this.options.executable,
      args: [...this.options.args],
      env: {
        ...process.env,
        LAZYTOOL_INTERNAL_TOKEN: this.options.token,
      },
    };
  }

  async start(): Promise<void> {
    if (!(["idle", "stopped"] as KernelSupervisorState[]).includes(this.state)) {
      throw new KernelRuntimeError("kernel.already_running", "Kernel process is already active", {
        state: this.state,
      });
    }
    this.resetForStart();
    this.state = "starting";
    const spec = this.buildSpawnSpec();
    const child = this.spawnKernel(spec.command, spec.args, { env: spec.env, stdio: "pipe" });
    this.child = child;
    child.stdout.on("data", (chunk: Buffer | string) => {
      this.stdoutBuffer = appendBounded(this.stdoutBuffer, chunk, this.logLimitBytes);
    });
    child.stderr.on("data", (chunk: Buffer | string) => {
      this.stderrBuffer = appendBounded(this.stderrBuffer, chunk, this.logLimitBytes);
    });

    await new Promise<void>((resolve, reject) => {
      let settled = false;
      const resolveOnce = () => {
        if (settled) return;
        settled = true;
        resolve();
      };
      const rejectOnce = (error: KernelRuntimeError) => {
        if (settled) return;
        settled = true;
        reject(error);
      };
      child.on("spawn", resolveOnce);
      child.on("error", (error) => {
        const failure = this.failure("kernel.spawn_failed", "Kernel process could not be spawned", {
          cause: error.message,
        });
        this.state = "failed";
        this.resolveFailure(failure);
        rejectOnce(failure);
      });
      child.on("exit", (code, signal) => {
        this.recordExit(code, signal);
        if (this.state === "starting") {
          const failure = this.failure("kernel.process_exited", "Kernel exited during startup", {
            code,
            signal,
          });
          this.state = "failed";
          this.resolveFailure(failure);
          rejectOnce(failure);
        } else if (this.state === "stopping") {
          this.state = "stopped";
        } else if (this.state === "ready") {
          const failure = this.failure("kernel.process_exited", "Kernel exited unexpectedly", {
            code,
            signal,
          });
          this.state = "failed";
          this.resolveFailure(failure);
        }
      });
    });
  }

  markReady(): void {
    if (this.state !== "starting") {
      throw new KernelRuntimeError("kernel.invalid_state", "Kernel cannot be marked ready", {
        state: this.state,
      });
    }
    this.state = "ready";
  }

  waitForFailure(): Promise<KernelRuntimeError> {
    return this.failurePromise;
  }

  async stop(requestGracefulShutdown?: () => Promise<unknown>): Promise<void> {
    const child = this.child;
    if (!child || this.hasExited) {
      this.child = undefined;
      this.state = "stopped";
      return;
    }
    if (this.state === "stopping") {
      await this.waitForExit(this.stopGraceMs);
      return;
    }

    this.state = "stopping";
    if (requestGracefulShutdown) {
      void Promise.resolve().then(requestGracefulShutdown).catch(() => undefined);
      if (await this.waitForExit(this.stopGraceMs)) {
        this.child = undefined;
        this.state = "stopped";
        return;
      }
    }
    child.kill("SIGTERM");
    if (!(await this.waitForExit(this.stopGraceMs))) {
      child.kill("SIGKILL");
      await this.waitForExit(this.stopGraceMs);
    }
    this.child = undefined;
    this.state = "stopped";
  }

  private resetForStart(): void {
    this.stdoutBuffer = Buffer.alloc(0);
    this.stderrBuffer = Buffer.alloc(0);
    this.hasExited = false;
    this.exitResult = undefined;
    this.exitWaiters.clear();
    this.failurePromise = new Promise<KernelRuntimeError>((resolve) => {
      this.resolveFailure = resolve;
    });
  }

  private recordExit(code: number | null, signal: NodeJS.Signals | null): void {
    this.hasExited = true;
    this.exitResult = { code, signal };
    for (const waiter of this.exitWaiters) waiter(this.exitResult);
    this.exitWaiters.clear();
  }

  private async waitForExit(timeoutMs: number): Promise<boolean> {
    if (this.hasExited) return true;
    return new Promise((resolve) => {
      const onExit = () => {
        clearTimeout(timeout);
        resolve(true);
      };
      const timeout = setTimeout(() => {
        this.exitWaiters.delete(onExit);
        resolve(false);
      }, timeoutMs);
      this.exitWaiters.add(onExit);
    });
  }

  private failure(code: string, message: string, details: Record<string, unknown>): KernelRuntimeError {
    return new KernelRuntimeError(code, message, {
      executable: this.options.executable,
      stderr: this.logs.stderr,
      ...details,
    });
  }
}

function appendBounded(current: Buffer, chunk: Buffer | string, limit: number): Buffer {
  const next = Buffer.concat([current, Buffer.isBuffer(chunk) ? chunk : Buffer.from(chunk)]);
  return next.byteLength <= limit ? next : next.subarray(next.byteLength - limit);
}

const defaultSpawn: SpawnKernel = (command, args, options) =>
  spawn(command, args, options) as unknown as ManagedChildProcess;
