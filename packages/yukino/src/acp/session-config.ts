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

export function sessionConfig(session: AgentSession): SessionConfigOption[] {
  const model = session.getModel();
  const currentValue = modelId(model);
  const models = session.getAvailableModels();
  const available = models.some(
    (candidate) => modelId(candidate) === currentValue,
  )
    ? models
    : [model, ...models];
  const labels = available.map(
    (candidate) => `${candidate.model} (${candidate.name})`,
  );
  return [
    {
      id: ACP_MODEL_CONFIG_ID,
      name: "Model",
      category: "model",
      type: "select",
      currentValue,
      options: available.map((candidate, index) => ({
        value: modelId(candidate),
        name:
          labels.indexOf(labels[index]) === labels.lastIndexOf(labels[index])
            ? labels[index]
            : `${labels[index]} [${String(index + 1)}]`,
      })),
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
