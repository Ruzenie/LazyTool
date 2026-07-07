// 工作台布局骨架，后续 Agent/RAG/Tools 页面都挂在这里。

import { ReactNode } from "react";

export function WorkspaceShell({ children }: { children: ReactNode }) {
  return (
    <main style={{ fontFamily: "system-ui, sans-serif", padding: 24 }}>
      <h1>LazyTool Next</h1>
      {children}
    </main>
  );
}
