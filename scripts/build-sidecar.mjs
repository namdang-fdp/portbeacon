import { execFileSync } from "node:child_process";
import { mkdirSync } from "node:fs";
import { resolve } from "node:path";

const host = () => execFileSync("rustc", ["--print", "host-tuple"], { encoding: "utf8" }).trim();
const target = process.argv[2] ?? process.env.TAURI_ENV_TARGET_TRIPLE ?? process.env.CARGO_BUILD_TARGET ?? host();
const [arch, , os, ...abi] = target.split("-");
const goArch = { x86_64: "amd64", aarch64: "arm64" }[arch];
const goOS = { linux: "linux", darwin: "darwin", windows: "windows" }[os];
if (!goArch || !goOS || (goOS === "linux" && abi.join("-") !== "gnu")) {
  throw new Error(`Unsupported PortBeacon target: ${target}`);
}

const root = resolve(import.meta.dirname, "..");
const outDir = resolve(root, "src-tauri/binaries");
const filename = `portbeacon-core-${target}${goOS === "windows" ? ".exe" : ""}`;
mkdirSync(outDir, { recursive: true });
execFileSync("go", ["build", "-trimpath", "-o", resolve(outDir, filename), "./cmd/portbeacon"], {
  cwd: resolve(root, "backend"),
  env: { ...process.env, CGO_ENABLED: "0", GOOS: goOS, GOARCH: goArch },
  stdio: "inherit",
});
