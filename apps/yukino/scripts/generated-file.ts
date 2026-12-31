import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, resolve } from "node:path";

export const root = resolve(import.meta.dirname, "../../..");
const vm = "apps/yukino/internal/js_vm";
const computer = "apps/yukino/tools/computer_use_assets";
export const outputs = {
  version: "apps/yukino/LATEST",
  buildInfo: "apps/yukino/internal/buildinfo/version.gen.go",
  codeMode: `${vm}/code_mode.gen.go`,
  prelude: `${vm}/prelude.js`,
  workflow: `${vm}/workflow.js`,
  wasm: `${vm}/quickjs.wasm`,
  palettes: "apps/yukino/internal/ui/palettes.json",
  remote: "apps/yukino/remote/testdata/host-failures.json",
  openai: "apps/yukino/llm/testdata/openai-expected.json",
  actions: "apps/yukino/tools/testdata/computer-expected.json",
  schema: `${computer}/schema.json`,
  mac: `${computer}/main.swift`,
  action: `${computer}/action.ps1`,
  compile: `${computer}/compile.ps1`,
  screenshot: `${computer}/screenshot.ps1`,
  settings: "apps/mcp/internal/config/settings.json",
  contracts: "apps/mcp/internal/tools/contracts.json",
};

export function syncFile(
  key: keyof typeof outputs,
  data: string | Buffer,
): void {
  const file = resolve(root, outputs[key]);
  if (existsSync(file) && readFileSync(file).equals(Buffer.from(data))) {
    return;
  }
  if (process.argv.includes("--check")) {
    throw new Error(`Stale or missing ${outputs[key]}. Run pnpm sync:go`);
  }
  mkdirSync(dirname(file), { recursive: true });
  writeFileSync(file, data);
  console.log(`Updated ${outputs[key]}`);
}
