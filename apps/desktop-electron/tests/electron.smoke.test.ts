import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { createRequire } from "node:module";
import { _electron as electronLauncher } from "playwright-core";
import { describe, expect, it } from "vitest";

const require = createRequire(import.meta.url);
const electronExecutable = require("electron") as string;
const desktopRoot = path.resolve(import.meta.dirname, "..");
const workspaceRoot = path.resolve(desktopRoot, "../..");

function targetName(): string {
  return `${process.platform}-${process.arch}`;
}

async function waitForReadyFile(runtimeDir: string): Promise<{ path: string; pid: number }> {
  const deadline = Date.now() + 15_000;
  while (Date.now() < deadline) {
    const file = fs.existsSync(runtimeDir)
      ? fs.readdirSync(runtimeDir).find((value) => value.endsWith(".ready.json"))
      : undefined;
    if (file) {
      const readyPath = path.join(runtimeDir, file);
      try {
        const payload = JSON.parse(fs.readFileSync(readyPath, "utf8")) as { pid: number };
        return { path: readyPath, pid: payload.pid };
      } catch {
        // Atomic publication may still be completing on networked CI filesystems.
      }
    }
    await new Promise((resolve) => setTimeout(resolve, 25));
  }
  throw new Error("Kernel ready file was not published");
}

async function waitForProcessExit(pid: number): Promise<void> {
  const deadline = Date.now() + 10_000;
  while (Date.now() < deadline) {
    try {
      process.kill(pid, 0);
    } catch {
      return;
    }
    await new Promise((resolve) => setTimeout(resolve, 25));
  }
  throw new Error(`Kernel process ${pid} remained after Electron exit`);
}

describe("Electron application smoke", () => {
  it("loads the sandbox preload and reaches the packaged Kernel sidecar", async () => {
    const userDataPath = fs.mkdtempSync(path.join(os.tmpdir(), "lazytool-electron-smoke-"));
    const kernelExecutable = path.join(
      workspaceRoot,
      "artifacts",
      "kernel",
      targetName(),
      process.platform === "win32" ? "lazytool-kernel.exe" : "lazytool-kernel",
    );
    expect(fs.existsSync(kernelExecutable)).toBe(true);
    const packagedExecutable = process.env.LAZYTOOL_PACKAGED_EXECUTABLE;
    const launchEnvironment = Object.fromEntries(
      Object.entries(process.env).filter((entry): entry is [string, string] => entry[1] !== undefined),
    );
    const electronApp = await electronLauncher.launch({
      executablePath: packagedExecutable ?? electronExecutable,
      args:
        packagedExecutable === undefined
          ? [path.join(desktopRoot, "dist", "main", "main.js"), `--user-data-dir=${userDataPath}`]
          : [`--user-data-dir=${userDataPath}`],
      env:
        packagedExecutable === undefined
          ? { ...launchEnvironment, LAZYTOOL_KERNEL_EXECUTABLE: kernelExecutable }
          : launchEnvironment,
    });

    let kernelPid: number | undefined;
    try {
      const page = await electronApp.firstWindow();
      await expect(
        page.evaluate(() => window.lazyTool.system.health()),
      ).resolves.toEqual({ status: "ok", kernelVersion: "0.1.0" });
      const ready = await waitForReadyFile(path.join(userDataPath, "runtime"));
      kernelPid = ready.pid;
    } finally {
      await electronApp.close();
    }

    if (kernelPid !== undefined) await waitForProcessExit(kernelPid);
  });
});
