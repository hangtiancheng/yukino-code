import type {
  GetTaskRequest,
  ListTasksRequest,
  ListTasksResponse,
  Message,
  SendMessageRequest,
  Task,
} from "@a2a-js/sdk";
import {
  DefaultRequestHandler,
  type ServerCallContext,
} from "@a2a-js/sdk/server";

import { DEFAULT_HISTORY_LENGTH } from "@/a2a/constants.js";

export class YukinoA2aRequestHandler extends DefaultRequestHandler {
  override sendMessage(
    params: SendMessageRequest,
    context: ServerCallContext,
  ): Promise<Message | Task> {
    return super.sendMessage(
      {
        ...params,
        configuration: {
          acceptedOutputModes: [],
          returnImmediately: false,
          taskPushNotificationConfig: undefined,
          ...params.configuration,
          historyLength:
            params.configuration?.historyLength ?? DEFAULT_HISTORY_LENGTH,
        },
      },
      context,
    );
  }

  override getTask(
    params: GetTaskRequest,
    context: ServerCallContext,
  ): Promise<Task> {
    return super.getTask(
      {
        ...params,
        historyLength: params.historyLength ?? DEFAULT_HISTORY_LENGTH,
      },
      context,
    );
  }

  override listTasks(
    params: ListTasksRequest,
    context: ServerCallContext,
  ): Promise<ListTasksResponse> {
    return super.listTasks(
      {
        ...params,
        historyLength: params.historyLength ?? DEFAULT_HISTORY_LENGTH,
      },
      context,
    );
  }
}
