import { EventEmitter } from "node:events";
import { PassThrough } from "node:stream";
import { describe, expect, it } from "vitest";

import { KernelSupervisor, ManagedChildProcess, SpawnKernel } from "./supervisor";

class FakeChild extends EventEmitter implements ManagedChildProcess {
  readonly stdout = new PassThrough();
  readonly stderr = new PassThrough();
  readonly killSignals: NodeJS.Signals[] = [];
  pid = 1234;
  exitCode: number | null = null;
  signalCode: NodeJS.Signals | null = null;
  exitOnKill = true;

  kill(signal: NodeJS.Signals = "SIGTERM"): boolean {
    this.killSignals.push(signal);
    if (this.exitOnKill || signal === "SIGKILL") {
      this.signalCode = signal;
      queueMicrotask(() => this.emit("exit", null, signal));
    }
    return true;
  }
}

function spawnWith(child: FakeChild, event: "spawn" | "exit" = "spawn"): SpawnKernel {
  return () => {
    queueMicrotask(() => {
      if (event === "spawn") child.emit("spawn");
      else child.emit("exit", 2, null);
    });
    return child;
  };
}

function supervisor(child: FakeChild, overrides: Partial<ConstructorParameters<typeof KernelSupervisor>[0]> = {}) {
  return new KernelSupervisor({
    executable: "/resources/kernel/darwin-arm64/lazytool-kernel",
    args: ["--listen", "unix", "--socket", "/tmp/kernel.sock"],
    token: "secret-token",
    spawnKernel: spawnWith(child),
    logLimitBytes: 16,
    stopGraceMs: 5,
    ...overrides,
  });
}

describe("KernelSupervisor", () => {
  it("passes token only through the child environment", () => {
    const child = new FakeChild();
    const instance = supervisor(child);

    const spec = instance.buildSpawnSpec();

    expect(spec.command).toContain("lazytool-kernel");
    expect(spec.args.join(" ")).not.toContain("secret-token");
    expect(spec.env.LAZYTOOL_INTERNAL_TOKEN).toBe("secret-token");
  });

  it("tracks startup and ready states while draining bounded logs", async () => {
    const child = new FakeChild();
    const instance = supervisor(child);

    await instance.start();
    child.stdout.write("0123456789");
    child.stderr.write("abcdefghijklmnopqrst");
    instance.markReady();

    expect(instance.state).toBe("ready");
    expect(instance.logs.stdout).toBe("0123456789");
    expect(Buffer.byteLength(instance.logs.stderr)).toBeLessThanOrEqual(16);
    expect(instance.logs.stderr).toBe("efghijklmnopqrst");
  });

  it("rejects startup when the process exits before spawn readiness", async () => {
    const child = new FakeChild();
    const instance = supervisor(child, { spawnKernel: spawnWith(child, "exit") });

    await expect(instance.start()).rejects.toMatchObject({ code: "kernel.process_exited" });
    expect(instance.state).toBe("failed");
  });

  it("reports an exit that happens after spawn but before Kernel readiness", async () => {
    const child = new FakeChild();
    const instance = supervisor(child);
    await instance.start();

    child.emit("exit", 3, null);

    await expect(instance.waitForFailure()).resolves.toMatchObject({
      code: "kernel.process_exited",
      details: expect.objectContaining({ code: 3 }),
    });
    expect(instance.state).toBe("failed");
  });

  it("waits for graceful termination", async () => {
    const child = new FakeChild();
    const instance = supervisor(child);
    await instance.start();
    instance.markReady();

    await instance.stop();

    expect(child.killSignals).toEqual(["SIGTERM"]);
    expect(instance.state).toBe("stopped");
  });

  it("lets the Kernel exit through a graceful shutdown request before sending signals", async () => {
    const child = new FakeChild();
    child.exitOnKill = false;
    const instance = supervisor(child);
    await instance.start();
    instance.markReady();
    let requests = 0;

    await instance.stop(async () => {
      requests += 1;
      queueMicrotask(() => child.emit("exit", 0, null));
    });

    expect(requests).toBe(1);
    expect(child.killSignals).toEqual([]);
    expect(instance.state).toBe("stopped");
  });

  it("force kills a process that ignores graceful termination", async () => {
    const child = new FakeChild();
    child.exitOnKill = false;
    const instance = supervisor(child);
    await instance.start();
    instance.markReady();

    await instance.stop();

    expect(child.killSignals).toEqual(["SIGTERM", "SIGKILL"]);
    expect(instance.state).toBe("stopped");
  });
});
