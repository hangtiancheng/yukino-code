import { dirname, extname } from "node:path";
import { fileURLToPath } from "node:url";

import { z } from "zod";

import { isSafeCommand } from "@/permissions/index.js";
import type { Sandbox, SandboxConfig } from "@/sandbox/index.js";
import { SANDBOX_UNAVAILABLE_ERROR } from "@/tools/constants.js";
import {
  BASH_BACKGROUND_DESCRIPTION,
  BASH_COMMAND_DESCRIPTION,
  BASH_DESCRIPTION,
} from "@/tools/prompts.js";
import type { PreparedShellCommand } from "@/tools/shell-process.js";
import { ShellTool } from "@/tools/shell-tool.js";
import type { ToolContext } from "@/tools/types.js";
import { asErrorString } from "@/utils/index.js";
import { canonicalPath, isPathWithin, resolveToolPath } from "@/utils/paths.js";
import { defaultShell, findShell } from "@/utils/shell.js";

const AccessRequest = z.object({
  id: z.number().int(),
  path: z.string(),
  write: z.boolean(),
});

function workspaceAccess(
  ctx: ToolContext,
  path: string,
  write: boolean,
): boolean {
  try {
    const file = canonicalPath(path);
    if (!isPathWithin(canonicalPath(ctx.cwd), file)) {
      return false;
    }
    const checker = ctx.permissionChecker;
    if (!checker) {
      return true;
    }
    const args = { file_path: file };
    const tool = write ? "WriteFile" : "ReadFile";
    const explicit = checker.checkExplicitRules(tool, args);
    if (explicit && explicit.effect !== "allow") {
      return false;
    }
    return (
      (write ? !checker.readOnly : checker.canReadSearchPath(file)) &&
      checker.check(tool, write ? "write" : "read", args).effect !== "deny"
    );
  } catch {
    return false;
  }
}

function javascriptShell(
  ctx: ToolContext,
  command: string,
): PreparedShellCommand {
  const readOnly = isSafeCommand(command);
  const helper = fileURLToPath(
    new URL(`./bash-worker${extname(import.meta.filename)}`, import.meta.url),
  );
  return {
    executable: process.execPath,
    args: [helper, command],
    env: { ELECTRON_RUN_AS_NODE: "1", SystemRoot: process.env.SystemRoot },
    onSpawn(child) {
      child.on("message", (message: unknown) => {
        const request = AccessRequest.safeParse(message);
        if (!request.success || !child.connected) {
          return;
        }
        const { id, path, write } = request.data;
        const allowed =
          (!write || !readOnly) && workspaceAccess(ctx, path, write);
        child.send({ id, allowed }, (error) => {
          if (error && child.connected) {
            child.kill();
          }
        });
      });
    },
  };
}

function automaticShell(
  ctx: ToolContext,
  command: string,
): PreparedShellCommand {
  const args = ["-c", command];
  const javascript = () => javascriptShell(ctx, command);
  const posix = (): PreparedShellCommand => {
    const sh = findShell("sh");
    return sh ? { executable: sh, args, fallback: javascript } : javascript();
  };
  const bash = findShell("bash");
  return bash ? { executable: bash, args, fallback: posix } : posix();
}

export class BashTool extends ShellTool {
  name = "Bash";
  description = BASH_DESCRIPTION;
  protected commandDescription = BASH_COMMAND_DESCRIPTION;
  protected backgroundDescription = BASH_BACKGROUND_DESCRIPTION;
  protected prefix = "bash";
  protected prompt = "$ ";

  shellPath?: string;
  shellCommandPrefix?: string;
  sandbox: Sandbox | null = null;
  sandboxRequired = false;
  sandboxConfig: SandboxConfig = {
    allowWrite: [],
    denyWrite: [],
    networkEnabled: true,
  };

  permissionArguments(args: Record<string, unknown>): Record<string, unknown> {
    const { command } = args;
    return this.shellCommandPrefix?.trim() &&
      typeof command === "string" &&
      command
      ? { ...args, command: `${this.shellCommandPrefix}\n${command}` }
      : args;
  }

  async dispose(): Promise<void> {
    await this.sandbox?.dispose?.();
    this.sandbox = null;
  }

  isConcurrencySafe(args: Record<string, unknown>): boolean {
    const command = this.permissionArguments(args).command;
    return typeof command === "string" && isSafeCommand(command);
  }

  protected async prepareCommand(
    ctx: ToolContext,
    command: string,
    outputPath: string,
  ): Promise<PreparedShellCommand> {
    if (!this.shellPath && !this.sandbox && !this.sandboxRequired) {
      return automaticShell(ctx, command);
    }
    const shellPath = this.shellPath || defaultShell();
    const executable =
      shellPath.includes("/") || shellPath.includes("\\") || shellPath === "~"
        ? resolveToolPath(ctx.cwd, shellPath)
        : shellPath;
    const sandbox = this.sandbox;
    if (!sandbox) {
      if (this.sandboxRequired) {
        throw new Error(SANDBOX_UNAVAILABLE_ERROR);
      }
      return { executable, args: ["-c", command] };
    }

    try {
      if (await sandbox.available()) {
        const prepared = await sandbox.prepare(
          command,
          {
            ...this.sandboxConfig,
            // Bind-based sandboxes need the stable output directory to mount.
            allowWrite: [
              ...(ctx.permissionChecker?.sandboxWriteRoots(
                this.sandboxConfig.allowWrite,
              ) ?? this.sandboxConfig.allowWrite),
              dirname(outputPath),
            ],
          },
          {
            cwd: ctx.cwd,
            abortSignal: ctx.abortSignal,
            commandId: ctx.toolCallId,
            shellPath: executable,
          },
        );
        const tempDirectory = ctx.permissionChecker?.sandboxTempDirectory();
        if (tempDirectory) {
          prepared.env = {
            ...process.env,
            ...prepared.env,
            TMPDIR: tempDirectory,
            TMP: tempDirectory,
            TEMP: tempDirectory,
          };
        }
        return prepared;
      }
    } catch (error) {
      throw new Error(`Error preparing sandbox: ${asErrorString(error)}`, {
        cause: error,
      });
    }
    throw new Error(
      `Error: ${sandbox.implementation} sandbox is unavailable${sandbox.availabilityError ? ` (${sandbox.availabilityError})` : ""}; command was not executed`,
    );
  }
}
