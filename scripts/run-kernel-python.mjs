import path from "node:path";
import { execFileSync } from "node:child_process";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const python =
  process.platform === "win32"
    ? path.join(root, "kernel", "python", ".venv", "Scripts", "python.exe")
    : path.join(root, "kernel", "python", ".venv", "bin", "python");

execFileSync(python, process.argv.slice(2), {
  cwd: root,
  env: {
    ...process.env,
    PYTHONPATH: path.join(root, "kernel", "python"),
  },
  stdio: "inherit",
});
