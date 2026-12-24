import { createHash } from "node:crypto";

import {
  RequestError,
  type SessionConfigOption,
  type SetSessionConfigOptionRequest,
} from "@agentclientprotocol/sdk";

import { ACP_MODEL_CONFIG_ID } from "@/acp/constants.js";
import type { ProviderConfig } from "@/config/provider-config.js";
import type { AgentSession } from "@/sdk/index.js";

function modelId(
  model: Pick<ProviderConfig, "name" | "protocol" | "base_url" | "model">,
): string {
  return createHash("sha256")
    .update(
      JSON.stringify([model.name, model.protocol, model.base_url, model.model]),
    )
    .digest("hex");
}

export function sessionConfig(
  session: Pick<AgentSession, "getModel" | "getAvailableModels">,
): SessionConfigOption[] {
  const model = session.getModel();
  const currentValue = modelId(model);
  const options = session.getAvailableModels().map((candidate) => ({
    value: modelId(candidate),
    name: `${candidate.model} (${candidate.name})`,
  }));
  if (!options.some((option) => option.value === currentValue)) {
    options.unshift({
      value: currentValue,
      name: `${model.model} (${model.name})`,
    });
  }
  const counts = new Map<string, number>();
  for (const { name } of options) {
    counts.set(name, (counts.get(name) ?? 0) + 1);
  }
  for (const [index, option] of options.entries()) {
    if (counts.get(option.name) !== 1) {
      option.name += ` [${String(index + 1)}]`;
    }
  }
  return [
    {
      id: ACP_MODEL_CONFIG_ID,
      name: "Model",
      category: "model",
      type: "select",
      currentValue,
      options,
    },
  ];
}

export async function setSessionConfig(
  session: AgentSession,
  { configId, value }: SetSessionConfigOptionRequest,
): Promise<void> {
  if (configId !== ACP_MODEL_CONFIG_ID || typeof value !== "string") {
    throw RequestError.invalidParams(
      { configId },
      "Unknown session config option or value",
    );
  }
  if (value === modelId(session.getModel())) {
    return;
  }
  const next = session
    .getAvailableModels()
    .find((model) => modelId(model) === value);
  if (!next) {
    throw RequestError.invalidParams({ configId, value }, "Unknown model");
  }
  await session.setConfiguredModel(next);
}
