import fs from "node:fs";
import path from "node:path";
import { execFileSync } from "node:child_process";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const releaseDir = path.join(root, "apps", "desktop-electron", "release");
const executableName = process.platform === "win32" ? "lazytool-next.exe" : "lazytool-next";
const packagedExecutable = findFile(releaseDir, (file) => {
  if (path.basename(file).toLowerCase() !== executableName) return false;
  if (process.platform === "darwin") return file.includes(`${path.sep}Contents${path.sep}MacOS${path.sep}`);
  return !file.includes(`${path.sep}resources${path.sep}`);
});
if (!packagedExecutable) throw new Error(`Packaged executable not found below ${releaseDir}`);

const environment = { ...process.env, LAZYTOOL_PACKAGED_EXECUTABLE: packagedExecutable };
if (process.platform === "linux") {
  execFileSync(
    "xvfb-run",
    ["-a", "pnpm", "--filter", "@lazytool/desktop", "test:smoke"],
    { cwd: root, env: environment, stdio: "inherit" },
  );
} else {
  execFileSync(
    process.platform === "win32" ? "pnpm.cmd" : "pnpm",
    ["--filter", "@lazytool/desktop", "test:smoke"],
    { cwd: root, env: environment, stdio: "inherit" },
  );
}

function findFile(directory, predicate) {
  if (!fs.existsSync(directory)) return undefined;
  for (const entry of fs.readdirSync(directory, { withFileTypes: true })) {
    const candidate = path.join(directory, entry.name);
    if (entry.isDirectory()) {
      const nested = findFile(candidate, predicate);
      if (nested) return nested;
    } else if (entry.isFile() && predicate(candidate)) {
      return candidate;
    }
  }
  return undefined;
}
