import path from "node:path";
import fs from "node:fs";
import { execFileSync } from "node:child_process";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const venv = path.join(root, "kernel", "python", ".venv");
const python =
  process.platform === "win32"
    ? path.join(venv, "Scripts", "python.exe")
    : path.join(venv, "bin", "python");
const environment = {
  ...process.env,
  UV_CACHE_DIR: process.env.UV_CACHE_DIR ?? path.join(root, ".build", "lazytool-next", "uv-cache"),
  UV_PYTHON_INSTALL_DIR:
    process.env.UV_PYTHON_INSTALL_DIR ?? path.join(root, ".build", "lazytool-next", "uv-python"),
};

if (!fs.existsSync(python)) {
  execFileSync("uv", ["venv", venv, "--python", "3.12"], { cwd: root, env: environment, stdio: "inherit" });
}
execFileSync(
  "uv",
  ["pip", "install", "--python", python, "-e", `${path.join(root, "kernel", "python")}[dev,build]`],
  { cwd: root, env: environment, stdio: "inherit" },
);
