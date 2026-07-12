// 组合 sidecar 发现、启动握手、HTTP/事件客户端和可靠关闭。

import crypto from "node:crypto";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";

import { BackendClient } from "../backend/client";
import { EventStreamClient, KernelEvent } from "../backend/eventStream";
import { BackendFacade, BackendJsonClient } from "../backend/facade";
import {
  KernelSupervisor,
  KernelSupervisorOptions,
  KernelSupervisorState,
} from "../backend/supervisor";
import { BackendEndpoint } from "../backend/types";
import type { components } from "../../shared/contracts.generated";
import { KernelRuntimeError } from "./errors";
import { resolveKernelExecutable } from "./executableResolver";

const KERNEL_PROTOCOL_VERSION = "1";

export type KernelRuntimeStatus = "idle" | "starting" | "ready" | "failed" | "stopping" | "stopped";

export type KernelSupervisorLike = {
  state: KernelSupervisorState | string;
  readonly logs: { stdout: string; stderr: string };
  readonly pid: number | undefined;
  start(): Promise<void>;
  markReady(): void;
  waitForFailure(): Promise<KernelRuntimeError>;
  stop(requestGracefulShutdown?: () => Promise<unknown>): Promise<void>;
};

export type RuntimeSupervisorFactory = (options: KernelSupervisorOptions) => KernelSupervisorLike;

export type RuntimeEventClient = {
  subscribe(
    onEvent: (event: KernelEvent) => void,
    options?: { signal?: AbortSignal; afterEventId?: string },
  ): Promise<void>;
};

export type KernelRuntimeOptions = {
  userDataPath: string;
  resourcesPath: string;
  platform: NodeJS.Platform;
  arch: string;
  isPackaged: boolean;
  developmentExecutable?: string;
  token?: string;
  processId?: number;
  startupTimeoutMs?: number;
  pollIntervalMs?: number;
  supervisorFactory?: RuntimeSupervisorFactory;
  backendClientFactory?: (endpoint: BackendEndpoint) => BackendJsonClient;
  eventClientFactory?: (endpoint: BackendEndpoint) => RuntimeEventClient;
};

type KernelReadyInfo = components["schemas"]["KernelReadyInfo"];

export class KernelRuntimeController {
  readonly readyFilePath: string;
  readonly socketPath: string | undefined;
  status: KernelRuntimeStatus = "idle";
  lastFailure: KernelRuntimeError | undefined;

  private readonly token: string;
  private readonly startupTimeoutMs: number;
  private readonly pollIntervalMs: number;
  private readonly supervisorFactory: RuntimeSupervisorFactory;
  private readonly backendClientFactory: (endpoint: BackendEndpoint) => BackendJsonClient;
  private readonly eventClientFactory: (endpoint: BackendEndpoint) => RuntimeEventClient;
  private supervisor: KernelSupervisorLike | undefined;
  private _facade: BackendFacade | undefined;
  private eventClient: RuntimeEventClient | undefined;
  private eventAbort: AbortController | undefined;
  private eventListener: ((event: KernelEvent) => void) | undefined;
  private stopPromise: Promise<void> | undefined;

  constructor(private readonly options: KernelRuntimeOptions) {
    const processId = options.processId ?? process.pid;
    const runtimeDir = path.join(options.userDataPath, "runtime");
    this.readyFilePath = path.join(runtimeDir, `kernel-${processId}.ready.json`);
    if (options.platform !== "win32") {
      const digest = crypto.createHash("sha256").update(options.userDataPath).digest("hex").slice(0, 12);
      this.socketPath = path.join(os.tmpdir(), `lazytool-${digest}`, `k-${processId}.sock`);
    }
    this.token = options.token ?? crypto.randomBytes(32).toString("hex");
    this.startupTimeoutMs = options.startupTimeoutMs ?? 10_000;
    this.pollIntervalMs = options.pollIntervalMs ?? 25;
    this.supervisorFactory = options.supervisorFactory ?? ((value) => new KernelSupervisor(value));
    this.backendClientFactory = options.backendClientFactory ?? ((endpoint) => new BackendClient(endpoint));
    this.eventClientFactory = options.eventClientFactory ?? ((endpoint) => new EventStreamClient(endpoint));
  }

  get facade(): BackendFacade {
    if (!this._facade) {
      throw new KernelRuntimeError("kernel.not_ready", "Kernel facade is unavailable before startup");
    }
    return this._facade;
  }

  async start(): Promise<void> {
    if (this.status !== "idle" && this.status !== "stopped") {
      throw new KernelRuntimeError("kernel.invalid_state", "Kernel runtime cannot start", {
        status: this.status,
      });
    }
    this.status = "starting";
    this.lastFailure = undefined;
    this.stopPromise = undefined;
    this.prepareRuntimePaths();
    const executable = resolveKernelExecutable({
      platform: this.options.platform,
      arch: this.options.arch,
      resourcesPath: this.options.resourcesPath,
      allowDevelopmentOverride: !this.options.isPackaged,
      ...(this.options.developmentExecutable === undefined
        ? {}
        : { developmentOverride: this.options.developmentExecutable }),
    });
    const args = this.buildArgs();
    this.supervisor = this.supervisorFactory({ executable, args, token: this.token });

    try {
      await this.supervisor.start();
      const ready = await this.waitForReadyFile(this.supervisor);
      const endpoint = this.endpointFromReady(ready);
      this._facade = new BackendFacade(this.backendClientFactory(endpoint));
      await this._facade.health();
      this.eventClient = this.eventClientFactory(endpoint);
      this.supervisor.markReady();
      this.status = "ready";
      void this.supervisor.waitForFailure().then((failure) => {
        if (this.status !== "ready") return;
        this.lastFailure = failure;
        this.status = "failed";
        this.publishUnavailable(failure);
        this.eventAbort?.abort();
      });
    } catch (error) {
      this.status = "failed";
      await this.supervisor.stop();
      this.cleanupRuntimeFiles();
      if (error instanceof KernelRuntimeError) {
        this.lastFailure = error;
        throw error;
      }
      const failure = new KernelRuntimeError(
        "kernel.startup_failed",
        "Kernel runtime failed to start",
        { stderr: this.supervisor.logs.stderr },
        { cause: error },
      );
      this.lastFailure = failure;
      throw failure;
    }
  }

  subscribeEvents(onEvent: (event: KernelEvent) => void): () => void {
    if (!this.eventClient || this.status !== "ready") {
      throw new KernelRuntimeError("kernel.not_ready", "Kernel event stream is unavailable");
    }
    this.eventAbort?.abort();
    const controller = new AbortController();
    this.eventAbort = controller;
    this.eventListener = onEvent;
    void this.eventClient.subscribe(onEvent, { signal: controller.signal }).catch(() => {
      if (!controller.signal.aborted) {
        const failure = new KernelRuntimeError(
          "backend.stream_failed",
          "Kernel event stream stopped unexpectedly",
        );
        this.lastFailure = failure;
        this.status = "failed";
        this.publishUnavailable(failure);
      }
    });
    return () => {
      controller.abort();
      if (this.eventListener === onEvent) this.eventListener = undefined;
    };
  }

  stop(): Promise<void> {
    if (!this.stopPromise) this.stopPromise = this.performStop();
    return this.stopPromise;
  }

  private async performStop(): Promise<void> {
    if (this.status === "stopped") return;
    this.status = "stopping";
    this.eventAbort?.abort();
    this.eventAbort = undefined;
    this.eventListener = undefined;
    await this.supervisor?.stop(
      this._facade === undefined ? undefined : () => this._facade!.shutdown(),
    );
    this.cleanupRuntimeFiles();
    this._facade = undefined;
    this.eventClient = undefined;
    this.status = "stopped";
  }

  private prepareRuntimePaths(): void {
    const runtimeDir = path.dirname(this.readyFilePath);
    fs.mkdirSync(runtimeDir, { recursive: true, mode: 0o700 });
    if (this.options.platform !== "win32") fs.chmodSync(runtimeDir, 0o700);
    fs.rmSync(this.readyFilePath, { force: true });
    if (this.socketPath) {
      fs.mkdirSync(path.dirname(this.socketPath), { recursive: true, mode: 0o700 });
      fs.chmodSync(path.dirname(this.socketPath), 0o700);
      fs.rmSync(this.socketPath, { force: true });
    }
  }

  private buildArgs(): string[] {
    if (this.options.platform === "win32") {
      return [
        "--listen",
        "tcp",
        "--host",
        "127.0.0.1",
        "--port",
        "0",
        "--ready-file",
        this.readyFilePath,
      ];
    }
    return [
      "--listen",
      "unix",
      "--socket",
      this.socketPath!,
      "--ready-file",
      this.readyFilePath,
    ];
  }

  private async waitForReadyFile(supervisor: KernelSupervisorLike): Promise<KernelReadyInfo> {
    const deadline = Date.now() + this.startupTimeoutMs;
    while (Date.now() <= deadline) {
      try {
        const parsed: unknown = JSON.parse(fs.readFileSync(this.readyFilePath, "utf8"));
        return validateReadyInfo(parsed, supervisor.pid, this.options.platform);
      } catch (error) {
        if (error instanceof KernelRuntimeError) throw error;
      }
      await Promise.race([
        delay(this.pollIntervalMs),
        supervisor.waitForFailure().then((error) => Promise.reject(error)),
      ]);
    }
    throw new KernelRuntimeError("kernel.startup_timeout", "Kernel did not publish readiness in time", {
      timeout_ms: this.startupTimeoutMs,
      stderr: supervisor.logs.stderr,
    });
  }

  private endpointFromReady(ready: KernelReadyInfo): BackendEndpoint {
    if (ready.transport === "unix") {
      return { mode: "socket", socketPath: ready.socket_path!, token: this.token };
    }
    return { mode: "tcp", host: ready.host!, port: ready.port!, token: this.token };
  }

  private cleanupRuntimeFiles(): void {
    fs.rmSync(this.readyFilePath, { force: true });
    if (this.socketPath) fs.rmSync(this.socketPath, { force: true });
  }

  private publishUnavailable(failure: KernelRuntimeError): void {
    this.eventListener?.({
      event_id: `evt_local_${crypto.randomUUID().replaceAll("-", "")}`,
      run_id: null,
      type: "kernel.unavailable",
      payload: {
        code: failure.code,
        message: failure.message,
        trace_id: failure.traceId,
      },
      created_at: new Date().toISOString(),
    });
  }
}

function validateReadyInfo(
  value: unknown,
  expectedPid: number | undefined,
  platform: NodeJS.Platform,
): KernelReadyInfo {
  if (!isRecord(value)) throw new Error("ready file is incomplete");
  const ready = value as Partial<KernelReadyInfo>;
  if (
    ready.protocol_version !== KERNEL_PROTOCOL_VERSION ||
    typeof ready.kernel_version !== "string" ||
    typeof ready.pid !== "number" ||
    (expectedPid !== undefined && ready.pid !== expectedPid)
  ) {
    throw new KernelRuntimeError("kernel.ready_invalid", "Kernel ready metadata is invalid", {
      ready: value,
    });
  }
  if (platform === "win32") {
    if (
      ready.transport !== "tcp" ||
      ready.host !== "127.0.0.1" ||
      typeof ready.port !== "number" ||
      ready.port <= 0 ||
      ready.port > 65535 ||
      ready.socket_path !== null
    ) {
      throw new KernelRuntimeError("kernel.ready_invalid", "Kernel TCP endpoint is invalid");
    }
  } else if (
    ready.transport !== "unix" ||
    typeof ready.socket_path !== "string" ||
    ready.socket_path.length === 0 ||
    ready.host !== null ||
    ready.port !== null
  ) {
    throw new KernelRuntimeError("kernel.ready_invalid", "Kernel Unix endpoint is invalid");
  }
  return ready as KernelReadyInfo;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function delay(ms: number): Promise<void> {
  return ms <= 0 ? Promise.resolve() : new Promise((resolve) => setTimeout(resolve, ms));
}
