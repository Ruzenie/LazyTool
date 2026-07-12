import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const target = `${process.platform}-${process.arch}`;
const source = path.join(root, "artifacts", "kernel", target);
const stagingRoot = path.join(root, ".build", "lazytool-next", "package-resources");
const destination = path.join(stagingRoot, "kernel", target);
if (!fs.existsSync(path.join(source, process.platform === "win32" ? "lazytool-kernel.exe" : "lazytool-kernel"))) {
  throw new Error(`Kernel artifact is missing for ${target}: ${source}`);
}
fs.rmSync(stagingRoot, { recursive: true, force: true });
fs.mkdirSync(path.dirname(destination), { recursive: true });
fs.cpSync(source, destination, { recursive: true });
process.stdout.write(`${destination}\n`);
