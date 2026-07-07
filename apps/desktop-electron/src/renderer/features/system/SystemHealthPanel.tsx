// 系统健康检查面板，用于验证 Renderer 到 Python 内核的安全链路。

import { useState } from "react";

type HealthState =
  | { status: "idle" }
  | { status: "loading" }
  | { status: "ready"; version: string }
  | { status: "failed"; message: string };

export function SystemHealthPanel() {
  const [health, setHealth] = useState<HealthState>({ status: "idle" });

  async function checkHealth() {
    setHealth({ status: "loading" });
    try {
      const response = await window.lazyTool.system.health();
      setHealth({ status: "ready", version: response.kernelVersion });
    } catch (error) {
      setHealth({ status: "failed", message: error instanceof Error ? error.message : "Unknown error" });
    }
  }

  return (
    <section>
      <button type="button" onClick={checkHealth}>
        Check Python Kernel
      </button>
      <pre>{JSON.stringify(health, null, 2)}</pre>
    </section>
  );
}
