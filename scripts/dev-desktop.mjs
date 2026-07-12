import http from "node:http";
import path from "node:path";
import { createRequire } from "node:module";
import { execFileSync, spawn } from "node:child_process";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const pnpm = process.platform === "win32" ? "pnpm.cmd" : "pnpm";
const target = `${process.platform}-${process.arch}`;
const kernelExecutable = path.join(
  root,
  "artifacts",
  "kernel",
  target,
  process.platform === "win32" ? "lazytool-kernel.exe" : "lazytool-kernel",
);
const desktopRoot = path.join(root, "apps", "desktop-electron");
const electronExecutable = createRequire(import.meta.url)("electron");

execFileSync(pnpm, ["kernel:build"], { cwd: root, stdio: "inherit" });
execFileSync(pnpm, ["--filter", "@lazytool/desktop", "build:main"], { cwd: root, stdio: "inherit" });
execFileSync(pnpm, ["--filter", "@lazytool/desktop", "build:preload"], { cwd: root, stdio: "inherit" });

const vite = spawn(pnpm, ["--filter", "@lazytool/desktop", "exec", "vite", "--host", "127.0.0.1"], {
  cwd: root,
  stdio: "inherit",
});
await waitForURL("http://127.0.0.1:5173", vite);

const electron = spawn(electronExecutable, [path.join(desktopRoot, "dist", "main", "main.js")], {
  cwd: root,
  env: {
    ...process.env,
    VITE_DEV_SERVER_URL: "http://127.0.0.1:5173",
    LAZYTOOL_KERNEL_EXECUTABLE: kernelExecutable,
  },
  stdio: "inherit",
});

const shutdown = () => {
  electron.kill("SIGTERM");
  vite.kill("SIGTERM");
};
process.once("SIGINT", shutdown);
process.once("SIGTERM", shutdown);
electron.once("exit", (code) => {
  vite.kill("SIGTERM");
  process.exitCode = code ?? 0;
});

function waitForURL(url, processHandle) {
  const deadline = Date.now() + 15_000;
  return new Promise((resolve, reject) => {
    const check = () => {
      if (processHandle.exitCode !== null) {
        reject(new Error(`Vite exited before becoming ready: ${processHandle.exitCode}`));
        return;
      }
      const request = http.get(url, (response) => {
        response.resume();
        resolve();
      });
      request.on("error", () => {
        if (Date.now() >= deadline) reject(new Error("Vite dev server did not become ready"));
        else setTimeout(check, 50);
      });
    };
    check();
  });
}
