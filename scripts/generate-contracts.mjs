import fs from "node:fs";
import path from "node:path";
import { execFileSync } from "node:child_process";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const python =
  process.platform === "win32"
    ? path.join(root, "kernel", "python", ".venv", "Scripts", "python.exe")
    : path.join(root, "kernel", "python", ".venv", "bin", "python");
const openapi = path.join(root, "contracts", "internal-api.openapi.json");
const generatedTypeScript = path.join(
  root,
  "apps",
  "desktop-electron",
  "src",
  "shared",
  "contracts.generated.ts",
);
const outputs = [
  openapi,
  path.join(root, "contracts", "events.schema.json"),
  path.join(root, "contracts", "errors.schema.json"),
  path.join(root, "contracts", "ready.schema.json"),
  generatedTypeScript,
];
const before = new Map(outputs.map((file) => [file, fs.existsSync(file) ? fs.readFileSync(file, "utf8") : undefined]));

execFileSync(python, ["-m", "lazytool_kernel.contract_export"], {
  cwd: root,
  env: {
    ...process.env,
    PYTHONPATH: path.join(root, "kernel", "python"),
  },
  stdio: "inherit",
});
execFileSync(
  process.execPath,
  [path.join(root, "node_modules", "openapi-typescript", "bin", "cli.js"), openapi, "-o", generatedTypeScript],
  { cwd: root, stdio: "inherit" },
);

if (process.argv.includes("--check")) {
  const changed = outputs.filter((file) => before.get(file) !== fs.readFileSync(file, "utf8"));
  if (changed.length > 0) {
    process.stderr.write(`Contract artifacts were stale:\n${changed.map((file) => `- ${path.relative(root, file)}`).join("\n")}\n`);
    process.exitCode = 1;
  }
}
