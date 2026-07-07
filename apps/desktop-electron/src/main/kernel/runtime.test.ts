import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { describe, expect, it } from "vitest";

import { createKernelRuntime, waitForKernelReady } from "./runtime";

describe("createKernelRuntime", () => {
  it("wires supervisor and facade without exposing token in argv", () => {
    const userDataPath = fs.mkdtempSync(path.join(os.tmpdir(), "lazytool-runtime-test-"));
    const runtime = createKernelRuntime({
      userDataPath,
      pid: 1234,
      token: "secret-token",
      pythonExecutable: "python3",
    });

    expect(runtime.socketPath).toBe(path.join(userDataPath, "runtime", "lazytool-1234.sock"));
    expect(runtime.supervisor.buildSpawnSpec().args.join(" ")).not.toContain("secret-token");
    expect(runtime.supervisor.buildSpawnSpec().env.LAZYTOOL_INTERNAL_TOKEN).toBe("secret-token");
  });

  it("creates runtime directory and removes stale socket path", () => {
    const userDataPath = fs.mkdtempSync(path.join(os.tmpdir(), "lazytool-runtime-test-"));
    const runtimeDir = path.join(userDataPath, "runtime");
    const staleSocketPath = path.join(runtimeDir, "lazytool-5678.sock");
    fs.mkdirSync(runtimeDir, { recursive: true });
    fs.writeFileSync(staleSocketPath, "stale");

    const runtime = createKernelRuntime({
      userDataPath,
      pid: 5678,
      token: "secret-token",
      pythonExecutable: "python3",
    });

    expect(fs.existsSync(runtimeDir)).toBe(true);
    expect(runtime.socketPath).toBe(staleSocketPath);
    expect(fs.existsSync(staleSocketPath)).toBe(false);
  });

  it("waits for health until the kernel is ready", async () => {
    let attempts = 0;
    await waitForKernelReady(
      {
        health: async () => {
          attempts += 1;
          if (attempts < 3) throw new Error("not ready");
          return { status: "ok", kernelVersion: "0.1.0" };
        },
      },
      { attempts: 3, delayMs: 0 },
    );
    expect(attempts).toBe(3);
  });

  it("fails readiness after retry budget is exhausted", async () => {
    await expect(
      waitForKernelReady(
        {
          health: async () => {
            throw new Error("not ready");
          },
        },
        { attempts: 2, delayMs: 0 },
      ),
    ).rejects.toThrow("Python Kernel did not become ready");
  });
});
