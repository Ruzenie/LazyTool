import { describe, expect, it } from "vitest";

import { createKernelRuntime } from "./runtime";

describe("createKernelRuntime", () => {
  it("wires supervisor and facade without exposing token in argv", () => {
    const runtime = createKernelRuntime({
      userDataPath: "/Users/me/Library/Application Support/LazyTool",
      pid: 1234,
      token: "secret-token",
      pythonExecutable: "python3",
    });

    expect(runtime.socketPath).toBe("/Users/me/Library/Application Support/LazyTool/runtime/lazytool-1234.sock");
    expect(runtime.supervisor.buildSpawnSpec().args.join(" ")).not.toContain("secret-token");
    expect(runtime.supervisor.buildSpawnSpec().env.LAZYTOOL_INTERNAL_TOKEN).toBe("secret-token");
  });
});
