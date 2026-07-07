// 最小应用壳，用于验证 Renderer -> preload -> main -> Kernel 健康检查链路。

import { useState } from "react";

type HealthState =
  | { status: "idle" }
  | { status: "loading" }
  | { status: "ready"; version: string }
  | { status: "failed"; message: string };

export function App() {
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
    <main style={{ fontFamily: "system-ui, sans-serif", padding: 24 }}>
      <h1>LazyTool Next</h1>
      <button type="button" onClick={checkHealth}>
        Check Python Kernel
      </button>
      <pre>{JSON.stringify(health, null, 2)}</pre>
    </main>
  );
}
