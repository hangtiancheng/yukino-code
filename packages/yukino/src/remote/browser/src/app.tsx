import { useCallback, useMemo, useState } from "react";

import { ActivityPanel } from "#/components/activity-panel.js";
import { AskUserDialog } from "#/components/ask-user-dialog.js";
import { InputArea } from "#/components/input-area.js";
import { InvitationForm } from "#/components/invitation-form.js";
import { MessageList } from "#/components/message-list.js";
import { Modal } from "#/components/modal.js";
import { ModelPicker } from "#/components/model-picker.js";
import { PlanApprovalDialog } from "#/components/plan-approval-dialog.js";
import { ProviderDialog } from "#/components/provider-dialog.js";
import { RewindDialog } from "#/components/rewind-dialog.js";
import { SessionPicker } from "#/components/session-picker.js";
import { StatusBar, ModelControls } from "#/components/status-bar.js";
import { ThinkingPicker } from "#/components/thinking-picker.js";
import { TodoProgress } from "#/components/todo-progress.js";
import { TreePicker } from "#/components/tree-picker.js";
import { WorkspaceHeader } from "#/components/workspace-header.js";
import { useChat } from "#/hooks/use-chat.js";
import { useTheme } from "#/hooks/use-theme.js";
import { useWebSocket } from "#/hooks/use-web-socket.js";
import { McpAppContext } from "#/lib/mcp-app-context.js";
import { isPendingRequest } from "#/types.js";
import type {
  ClientMessage,
  PermissionResponse,
  PlanChoice,
  ProviderSavePayload,
  RewindChoice,
} from "#/types.js";
import { nextPermissionMode } from "@/theme/status.js";

export function App() {
  const {
    state,
    dispatchMessage,
    setConnection,
    closePlanApproval,
    closeSessions,
    closeTree,
    closeModelPicker,
    closeProviderPicker,
    closeRewindPicker,
    closeThinkingPicker,
    openThinkingPicker,
    appendHistory,
    consumeImageResult,
  } = useChat();

  const { theme, toggleTheme } = useTheme();
  const [activityOpen, setActivityOpen] = useState(false);

  const { send, requestApp } = useWebSocket({
    onMessage: dispatchMessage,
    onOpen: () => {
      setConnection("connected");
    },
    onAuthRequired: () => {
      setConnection("unauthorized");
    },
    onClose: () => {
      setConnection("reconnecting");
    },
  });

  const handleSend = useCallback(
    (text: string) => {
      const msg: ClientMessage = {
        type: "user_message",
        data: { content: text },
      };
      if (send(msg) === "dropped") {
        return false;
      }
      appendHistory(text);
      return true;
    },
    [appendHistory, send],
  );

  const handleCancel = useCallback(() => {
    send({ type: "cancel", data: null });
  }, [send]);

  const handleRespondPermission = useCallback(
    (id: string, response: PermissionResponse) => {
      send({
        type: "permission_response",
        data: { id, response },
      });
    },
    [send],
  );

  const handleAnswerAsk = useCallback(
    (id: string, answers: Record<string, string>) => {
      send({
        type: "ask_user_response",
        data: { id, answers },
      });
    },
    [send],
  );

  const handlePlanChoice = useCallback(
    (choice: PlanChoice, feedback?: string) => {
      if (
        state.planApproval &&
        send({
          type: "plan_approval_response",
          data: { id: state.planApproval.id, choice, feedback },
        }) === "sent"
      ) {
        closePlanApproval();
      }
    },
    [closePlanApproval, state.planApproval, send],
  );

  const handlePickSession = useCallback(
    (id: string) => {
      const target = state.sessions?.find(
        (session) => `${session.projectKey}:${session.id}` === id,
      );
      if (!target) {
        return;
      }
      closeSessions();
      send({
        type: "user_message",
        data: {
          content: `/resume ${JSON.stringify({ id: target.id, cwd: target.cwd })}`,
        },
      });
    },
    [closeSessions, send, state.sessions],
  );

  const cyclePermissionMode = useCallback(() => {
    const mode = nextPermissionMode(state.permissionMode || "default");
    send({ type: "set_permission_mode", data: { mode } });
  }, [state.permissionMode, send]);

  const handleModelSelect = useCallback(
    (model: string) => {
      closeModelPicker();
      send({ type: "model_select", data: { model } });
    },
    [closeModelPicker, send],
  );

  const handleProviderSelect = useCallback(
    (index: number) => {
      closeProviderPicker();
      send({ type: "provider_select", data: { index } });
    },
    [closeProviderPicker, send],
  );

  const handleProviderSave = useCallback(
    (form: ProviderSavePayload) => {
      closeProviderPicker();
      send({ type: "provider_save", data: form });
    },
    [closeProviderPicker, send],
  );

  const handleRewindAction = useCallback(
    (snapshotId: string, action: RewindChoice) => {
      closeRewindPicker();
      send({ type: "rewind_action", data: { snapshotId, action } });
    },
    [closeRewindPicker, send],
  );

  const handleThinkingSelect = useCallback(
    (level: string) => {
      closeThinkingPicker();
      send({ type: "user_message", data: { content: `/thinking ${level}` } });
    },
    [closeThinkingPicker, send],
  );

  const handleRequestFileCompletions = useCallback(
    (requestId: string, query: string) => {
      send({ type: "file_complete_request", data: { requestId, query } });
    },
    [send],
  );

  const handleUploadImage = useCallback(
    (clientId: string, name: string, dataBase64: string) => {
      const status = send({
        type: "image_upload",
        data: { clientId, name, dataBase64 },
      });
      if (status === "dropped") {
        // Offline: an upload is never queued (large, and it resolves via a
        // server reply). Surface a local failure so the pending upload clears
        // instead of spinning forever.
        dispatchMessage({
          type: "image_error",
          data: { clientId, message: "Image upload failed: not connected." },
        });
      }
    },
    [send, dispatchMessage],
  );

  const handleBackgroundShells = useCallback(() => {
    send({ type: "background_shells", data: {} });
  }, [send]);

  const onWarmingControl = useCallback(
    (action: "stop" | "resume") => {
      handleSend(`/warming ${action}`);
    },
    [handleSend],
  );
  const openModelPicker = useCallback(() => {
    send({ type: "model_list_request", data: {} });
  }, [send]);
  const openActivity = useCallback(() => {
    setActivityOpen(true);
  }, []);
  const mcpApp = useMemo(
    () => ({ request: requestApp, sendMessage: handleSend, theme }),
    [requestApp, handleSend, theme],
  );

  const agentCount =
    state.subagents.filter((agent) => agent.status === "running").length +
    state.backgroundTasks.filter((task) => task.status === "running").length +
    state.teammates.length;

  const welcome = useMemo(
    () => ({
      session: state.session,
      onHelp: () => {
        handleSend("/help");
      },
      connection: state.connection,
    }),
    [state.session, handleSend, state.connection],
  );

  const controls = useMemo(
    () => (
      <ModelControls
        connection={state.connection}
        model={state.model}
        provider={state.provider}
        permissionMode={state.permissionMode}
        thinkingLevel={state.thinkingLevel}
        onCycleMode={cyclePermissionMode}
        onOpenModelPicker={openModelPicker}
        onOpenThinkingPicker={openThinkingPicker}
      />
    ),
    [
      state.connection,
      state.model,
      state.provider,
      state.permissionMode,
      state.thinkingLevel,
      cyclePermissionMode,
      openModelPicker,
      openThinkingPicker,
    ],
  );

  return (
    <div className="yukino-app flex h-dvh w-full flex-col bg-canvas font-sans text-sm text-foreground antialiased">
      <WorkspaceHeader
        cwd={state.cwd}
        session={state.session}
        connection={state.connection}
        theme={theme}
        agentCount={agentCount}
        onToggleTheme={toggleTheme}
        onOpenActivity={openActivity}
        onResume={() => {
          handleSend("/resume");
        }}
      />
      {state.connection === "unauthorized" ? (
        <InvitationForm />
      ) : (
        <>
          <McpAppContext.Provider value={mcpApp}>
            <MessageList
              items={state.items}
              revision={state.transcriptRevision}
              welcome={welcome}
              onRespondPermission={handleRespondPermission}
              onAnswerAsk={handleAnswerAsk}
            />
          </McpAppContext.Provider>
          {state.todos && <TodoProgress todos={state.todos} />}
          <InputArea
            connection={state.connection}
            controls={controls}
            awaitingSetup={
              !!state.projectTrust ||
              (!state.session && state.items.some(isPendingRequest))
            }
            prefill={state.prefill}
            streaming={state.streaming}
            thinkingLevel={state.thinkingLevel}
            commands={state.commands}
            steering={state.steering}
            followUps={state.followUps}
            history={state.history}
            fileMatches={state.fileMatches}
            imageResults={state.imageResults}
            onSend={handleSend}
            onCancel={handleCancel}
            onRequestFileCompletions={handleRequestFileCompletions}
            onUploadImage={handleUploadImage}
            onConsumeImageResult={consumeImageResult}
            onBackgroundShells={handleBackgroundShells}
          />
          <StatusBar
            usage={state.usage}
            runtimeStatus={state.runtimeStatus}
            onWarmingControl={onWarmingControl}
            sandboxEnabled={state.sandboxEnabled}
            sandboxAutoAllow={state.sandboxAutoAllow}
          />
          {state.projectTrust && (
            <Modal label="Workspace trust">
              <div className="overflow-y-auto p-5 sm:p-6">
                <AskUserDialog
                  key={state.projectTrust.id}
                  item={state.projectTrust}
                  connected={state.connection === "connected"}
                  onAnswer={handleAnswerAsk}
                  trust
                />
              </div>
            </Modal>
          )}
          {state.planApproval && (
            <PlanApprovalDialog
              key={state.planApproval.id}
              request={state.planApproval}
              connected={state.connection === "connected"}
              onChoose={handlePlanChoice}
            />
          )}
          {state.tree && (
            <TreePicker
              rows={state.tree}
              onControl={(command) => {
                handleSend(`/tree ${command}`);
              }}
              onClose={closeTree}
              onPick={(id) => {
                closeTree();
                handleSend(
                  `/tree go ${id}${state.treeSummary === undefined ? "" : ` --summary ${state.treeSummary}`}`,
                );
              }}
            />
          )}
          {state.sessions && (
            <SessionPicker
              sessions={state.sessions}
              onPick={handlePickSession}
              onClose={closeSessions}
            />
          )}
          {state.modelPicker && (
            <ModelPicker
              state={state.modelPicker}
              onSelect={handleModelSelect}
              onClose={closeModelPicker}
            />
          )}
          {state.providerPicker && (
            <ProviderDialog
              state={state.providerPicker}
              onSelect={handleProviderSelect}
              onSave={handleProviderSave}
              onClose={closeProviderPicker}
            />
          )}
          {state.rewindPicker && (
            <RewindDialog
              snapshots={state.rewindPicker}
              onAction={handleRewindAction}
              onClose={closeRewindPicker}
            />
          )}
          {state.thinkingPicker && (
            <ThinkingPicker
              form={state.thinkingPicker}
              onSelect={handleThinkingSelect}
              onClose={closeThinkingPicker}
            />
          )}
          {activityOpen && (
            <ActivityPanel
              subagents={state.subagents}
              backgroundTasks={state.backgroundTasks}
              teammates={state.teammates}
              onClose={() => {
                setActivityOpen(false);
              }}
            />
          )}
        </>
      )}
    </div>
  );
}
