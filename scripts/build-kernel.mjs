import fs from "node:fs";
import path from "node:path";
import { execFileSync } from "node:child_process";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const python =
  process.platform === "win32"
    ? path.join(root, "kernel", "python", ".venv", "Scripts", "python.exe")
    : path.join(root, "kernel", "python", ".venv", "bin", "python");
const target = `${process.platform}-${process.arch}`;
const artifactDir = path.join(root, "artifacts", "kernel", target);
const workDir = path.join(root, ".build", "lazytool-next", "pyinstaller", target);
const distDir = path.join(root, ".build", "lazytool-next", "pyinstaller-dist", target);
fs.rmSync(artifactDir, { recursive: true, force: true });
fs.rmSync(distDir, { recursive: true, force: true });
fs.mkdirSync(workDir, { recursive: true });
fs.mkdirSync(distDir, { recursive: true });

execFileSync(
  python,
  [
    "-m",
    "PyInstaller",
    "--clean",
    "--noconfirm",
    "--distpath",
    distDir,
    "--workpath",
    workDir,
    "lazytool-kernel.spec",
  ],
  {
    cwd: path.join(root, "kernel", "python"),
    env: {
      ...process.env,
      PYINSTALLER_CONFIG_DIR: path.join(root, ".build", "lazytool-next", "pyinstaller-cache"),
    },
    stdio: "inherit",
  },
);

fs.cpSync(path.join(distDir, "lazytool-kernel"), artifactDir, { recursive: true });
const executable = path.join(artifactDir, process.platform === "win32" ? "lazytool-kernel.exe" : "lazytool-kernel");
if (process.platform !== "win32") fs.chmodSync(executable, 0o755);
process.stdout.write(`${executable}\n`);
