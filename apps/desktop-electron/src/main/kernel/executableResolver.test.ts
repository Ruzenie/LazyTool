import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { describe, expect, it } from "vitest";

import { resolveKernelExecutable } from "./executableResolver";

function createExecutable(root: string, platform: NodeJS.Platform, arch: string): string {
  const filename = platform === "win32" ? "lazytool-kernel.exe" : "lazytool-kernel";
  const executable = path.join(root, "kernel", `${platform}-${arch}`, filename);
  fs.mkdirSync(path.dirname(executable), { recursive: true });
  fs.writeFileSync(executable, "fixture");
  fs.chmodSync(executable, 0o700);
  return executable;
}

describe("resolveKernelExecutable", () => {
  it.each([
    ["darwin", "arm64"],
    ["darwin", "x64"],
    ["win32", "arm64"],
    ["win32", "x64"],
    ["linux", "arm64"],
    ["linux", "x64"],
  ] as const)("resolves packaged %s-%s sidecar", (platform, arch) => {
    const resourcesPath = fs.mkdtempSync(path.join(os.tmpdir(), "lazytool-resources-"));
    const expected = createExecutable(resourcesPath, platform, arch);

    const actual = resolveKernelExecutable({
      platform,
      arch,
      resourcesPath,
      allowDevelopmentOverride: false,
    });

    expect(actual).toBe(expected);
  });

  it("uses an explicit absolute development override", () => {
    const directory = fs.mkdtempSync(path.join(os.tmpdir(), "lazytool-kernel-"));
    const executable = path.join(directory, "dev-kernel");
    fs.writeFileSync(executable, "fixture");
    fs.chmodSync(executable, 0o700);

    expect(
      resolveKernelExecutable({
        platform: "darwin",
        arch: "arm64",
        resourcesPath: "/unused",
        developmentOverride: executable,
        allowDevelopmentOverride: true,
      }),
    ).toBe(executable);
  });

  it("does not allow development overrides in packaged mode", () => {
    expect(() =>
      resolveKernelExecutable({
        platform: "darwin",
        arch: "arm64",
        resourcesPath: "/missing",
        developmentOverride: "/tmp/python3",
        allowDevelopmentOverride: false,
      }),
    ).toThrow(expect.objectContaining({ code: "kernel.executable_missing" }));
  });

  it("rejects missing, non-file, and non-executable sidecars", () => {
    const resourcesPath = fs.mkdtempSync(path.join(os.tmpdir(), "lazytool-resources-"));
    expect(() =>
      resolveKernelExecutable({
        platform: "darwin",
        arch: "arm64",
        resourcesPath,
        allowDevelopmentOverride: false,
      }),
    ).toThrow(expect.objectContaining({ code: "kernel.executable_missing" }));

    const directoryPath = path.join(resourcesPath, "directory-kernel");
    fs.mkdirSync(directoryPath);
    expect(() =>
      resolveKernelExecutable({
        platform: "darwin",
        arch: "arm64",
        resourcesPath,
        developmentOverride: directoryPath,
        allowDevelopmentOverride: true,
      }),
    ).toThrow(expect.objectContaining({ code: "kernel.executable_invalid" }));

    const executable = createExecutable(resourcesPath, "darwin", "arm64");
    fs.chmodSync(executable, 0o600);
    expect(() =>
      resolveKernelExecutable({
        platform: "darwin",
        arch: "arm64",
        resourcesPath,
        allowDevelopmentOverride: false,
      }),
    ).toThrow(expect.objectContaining({ code: "kernel.executable_invalid" }));
  });
});
