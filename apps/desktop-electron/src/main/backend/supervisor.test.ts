import { describe, expect, it } from "vitest";

import { KernelSupervisor } from "./supervisor";

describe("KernelSupervisor", () => {
  it("builds private ipc arguments without exposing token in argv", () => {
    const supervisor = new KernelSupervisor({
      pythonExecutable: "python3",
      kernelModule: "lazytool_kernel",
      socketPath: "/tmp/lazytool-test.sock",
      token: "secret-token",
    });

    const spec = supervisor.buildSpawnSpec();
    expect(spec.command).toBe("python3");
    expect(spec.args).toEqual(["-m", "lazytool_kernel", "--listen", "ipc", "--socket", "/tmp/lazytool-test.sock"]);
    expect(spec.args.join(" ")).not.toContain("secret-token");
    expect(spec.env.LAZYTOOL_INTERNAL_TOKEN).toBe("secret-token");
  });

  it("creates socket path under app support runtime directory", () => {
    const socketPath = KernelSupervisor.socketPathForRuntimeDir("/Users/me/Library/Application Support/LazyTool/runtime", 1234);
    expect(socketPath).toBe("/Users/me/Library/Application Support/LazyTool/runtime/lazytool-1234.sock");
  });
});
