// Renderer 应用组合入口，业务 UI 放在 features，通用布局放在 shared。

import { SystemHealthPanel } from "./features/system/SystemHealthPanel";
import { WorkspaceShell } from "./shared/layout/WorkspaceShell";

export function App() {
  return (
    <WorkspaceShell>
      <SystemHealthPanel />
    </WorkspaceShell>
  );
}
