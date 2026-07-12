// 解析随应用交付的当前平台 Kernel sidecar，禁止 PATH 回退。

import fs from "node:fs";
import path from "node:path";

import { KernelRuntimeError } from "./errors";

export type KernelExecutableResolverOptions = {
  platform: NodeJS.Platform;
  arch: string;
  resourcesPath: string;
  developmentOverride?: string;
  allowDevelopmentOverride: boolean;
};

export function resolveKernelExecutable(options: KernelExecutableResolverOptions): string {
  const candidate =
    options.allowDevelopmentOverride && options.developmentOverride
      ? validateOverride(options.developmentOverride)
      : packagedPath(options);
  validateExecutable(candidate, options.platform);
  return candidate;
}

function packagedPath(options: KernelExecutableResolverOptions): string {
  if (!(["darwin", "win32", "linux"] as string[]).includes(options.platform)) {
    throw new KernelRuntimeError("kernel.platform_unsupported", "Unsupported Kernel platform", {
      platform: options.platform,
    });
  }
  if (!(["arm64", "x64"] as string[]).includes(options.arch)) {
    throw new KernelRuntimeError("kernel.arch_unsupported", "Unsupported Kernel architecture", {
      arch: options.arch,
    });
  }
  const filename = options.platform === "win32" ? "lazytool-kernel.exe" : "lazytool-kernel";
  return path.resolve(
    options.resourcesPath,
    "kernel",
    `${options.platform}-${options.arch}`,
    filename,
  );
}

function validateOverride(override: string): string {
  if (!path.isAbsolute(override)) {
    throw new KernelRuntimeError(
      "kernel.executable_invalid",
      "Kernel development override must be an absolute path",
      { executable: override },
    );
  }
  return path.normalize(override);
}

function validateExecutable(candidate: string, platform: NodeJS.Platform): void {
  let stat: fs.Stats;
  try {
    stat = fs.statSync(candidate);
  } catch {
    throw new KernelRuntimeError("kernel.executable_missing", "Packaged Kernel executable was not found", {
      executable: candidate,
    });
  }
  if (!stat.isFile()) {
    throw new KernelRuntimeError("kernel.executable_invalid", "Kernel executable path is not a file", {
      executable: candidate,
    });
  }
  if (platform !== "win32") {
    try {
      fs.accessSync(candidate, fs.constants.X_OK);
    } catch {
      throw new KernelRuntimeError("kernel.executable_invalid", "Kernel sidecar is not executable", {
        executable: candidate,
      });
    }
  }
}
