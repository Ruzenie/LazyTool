import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { describe, expect, it } from "vitest";

import { BackendEndpoint } from "../backend/types";
import { KernelEvent } from "../backend/eventStream";
import { KernelRuntimeError } from "./errors";
import {
  KernelRuntimeController,
  KernelSupervisorLike,
  RuntimeSupervisorFactory,
} from "./runtime";
import { KernelSupervisorState } from "../backend/supervisor";

class FakeSupervisor implements KernelSupervisorLike {
  state: KernelSupervisorState = "idle";
  readonly logs = { stdout: "", stderr: "" };
  readonly pid = 444;
  stopCalls = 0;
  private resolveFailure!: (error: KernelRuntimeError) => void;
  private readonly failure = new Promise<KernelRuntimeError>((resolve) => {
    this.resolveFailure = resolve;
  });

  constructor(private readonly onStart: () => void) {}

  async start(): Promise<void> {
    this.state = "starting";
    this.onStart();
  }

  markReady(): void {
    this.state = "ready";
  }

  waitForFailure(): Promise<KernelRuntimeError> {
    return this.failure;
  }

  async stop(requestGracefulShutdown?: () => Promise<unknown>): Promise<void> {
    this.stopCalls += 1;
    await requestGracefulShutdown?.();
    this.state = "stopped";
  }

  fail(): void {
    this.state = "failed";
    this.resolveFailure(new KernelRuntimeError("kernel.process_exited", "Kernel exited"));
  }
}

function createExecutable(resourcesPath: string, platform: NodeJS.Platform, arch: string): string {
  const filename = platform === "win32" ? "lazytool-kernel.exe" : "lazytool-kernel";
  const executable = path.join(resourcesPath, "kernel", `${platform}-${arch}`, filename);
  fs.mkdirSync(path.dirname(executable), { recursive: true });
  fs.writeFileSync(executable, "fixture");
  fs.chmodSync(executable, 0o700);
  return executable;
}

function writeReadyFile(args: string[], platform: NodeJS.Platform): void {
  const readyIndex = args.indexOf("--ready-file");
  const readyFile = args[readyIndex + 1];
  if (!readyFile) throw new Error("missing ready file arg");
  fs.mkdirSync(path.dirname(readyFile), { recursive: true });
  const payload =
    platform === "win32"
      ? {
          protocol_version: "1",
          kernel_version: "0.1.0",
          pid: 444,
          transport: "tcp",
          socket_path: null,
          host: "127.0.0.1",
          port: 43123,
        }
      : {
          protocol_version: "1",
          kernel_version: "0.1.0",
          pid: 444,
          transport: "unix",
          socket_path: args[args.indexOf("--socket") + 1],
          host: null,
          port: null,
        };
  fs.writeFileSync(readyFile, JSON.stringify(payload));
}

function setup(platform: NodeJS.Platform) {
  const userDataPath = fs.mkdtempSync(path.join(os.tmpdir(), "lazytool-user-data-"));
  const resourcesPath = fs.mkdtempSync(path.join(os.tmpdir(), "lazytool-resources-"));
  createExecutable(resourcesPath, platform, "arm64");
  let supervisor: FakeSupervisor | undefined;
  let seenEndpoint: BackendEndpoint | undefined;
  let shutdownRequests = 0;
  const supervisorFactory: RuntimeSupervisorFactory = (options) => {
    supervisor = new FakeSupervisor(() => writeReadyFile(options.args, platform));
    return supervisor;
  };
  const controller = new KernelRuntimeController({
    userDataPath,
    resourcesPath,
    platform,
    arch: "arm64",
    isPackaged: true,
    token: "secret-token",
    processId: 1234,
    startupTimeoutMs: 100,
    pollIntervalMs: 0,
    supervisorFactory,
    backendClientFactory: (endpoint) => {
      seenEndpoint = endpoint;
      return {
        getJson: async <T>() => ({ status: "ok", kernel_version: "0.1.0" }) as T,
        requestJson: async <T>() => {
          shutdownRequests += 1;
          return { status: "stopping" } as T;
        },
      };
    },
    eventClientFactory: () => ({
      subscribe: async () => undefined,
    }),
  });
  return {
    controller,
    getSupervisor: () => supervisor,
    getEndpoint: () => seenEndpoint,
    getShutdownRequests: () => shutdownRequests,
  };
}

describe("KernelRuntimeController", () => {
  it("uses a private short Unix socket on macOS and confirms health", async () => {
    const runtime = setup("darwin");

    await runtime.controller.start();

    const endpoint = runtime.getEndpoint();
    expect(endpoint).toMatchObject({ mode: "socket", token: "secret-token" });
    if (endpoint?.mode !== "socket") throw new Error("expected socket endpoint");
    expect(endpoint.socketPath.length).toBeLessThan(100);
    expect(runtime.controller.status).toBe("ready");
    await expect(runtime.controller.facade.health()).resolves.toEqual({
      status: "ok",
      kernelVersion: "0.1.0",
    });
  });

  it("uses loopback TCP on Windows", async () => {
    const runtime = setup("win32");

    await runtime.controller.start();

    expect(runtime.getEndpoint()).toEqual({
      mode: "tcp",
      host: "127.0.0.1",
      port: 43123,
      token: "secret-token",
    });
  });

  it("cleans up partial startup when the ready file times out", async () => {
    const userDataPath = fs.mkdtempSync(path.join(os.tmpdir(), "lazytool-user-data-"));
    const resourcesPath = fs.mkdtempSync(path.join(os.tmpdir(), "lazytool-resources-"));
    createExecutable(resourcesPath, "darwin", "arm64");
    const supervisor = new FakeSupervisor(() => undefined);
    const controller = new KernelRuntimeController({
      userDataPath,
      resourcesPath,
      platform: "darwin",
      arch: "arm64",
      isPackaged: true,
      startupTimeoutMs: 5,
      pollIntervalMs: 0,
      supervisorFactory: () => supervisor,
    });

    await expect(controller.start()).rejects.toMatchObject({ code: "kernel.startup_timeout" });
    expect(supervisor.stopCalls).toBe(1);
    expect(controller.status).toBe("failed");
  });

  it("stops idempotently and removes runtime files", async () => {
    const runtime = setup("darwin");
    await runtime.controller.start();
    const readyFile = runtime.controller.readyFilePath;
    expect(fs.existsSync(readyFile)).toBe(true);

    await Promise.all([runtime.controller.stop(), runtime.controller.stop()]);

    expect(runtime.getSupervisor()?.stopCalls).toBe(1);
    expect(runtime.getShutdownRequests()).toBe(1);
    expect(fs.existsSync(readyFile)).toBe(false);
    expect(runtime.controller.status).toBe("stopped");
  });

  it("marks the runtime failed immediately when a ready Kernel exits", async () => {
    const runtime = setup("darwin");
    await runtime.controller.start();
    const events: KernelEvent[] = [];
    runtime.controller.subscribeEvents((event) => events.push(event));

    runtime.getSupervisor()?.fail();
    await new Promise((resolve) => setTimeout(resolve, 0));

    expect(runtime.controller.status).toBe("failed");
    expect(events).toEqual([
      expect.objectContaining({
        type: "kernel.unavailable",
        payload: expect.objectContaining({ code: "kernel.process_exited" }),
      }),
    ]);
  });
});
