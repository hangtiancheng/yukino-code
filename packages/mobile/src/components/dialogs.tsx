import { useTranslation } from "react-i18next";
import { useState } from "react";
import { Text } from "react-native";
import {
  PROTOCOLS,
  displayMessage,
  modes,
  type ProviderListPayload,
  ProviderSaveSchema,
  type ClientMessage,
  type ChatApi,
  type ProviderSavePayload,
  type PlanApprovalPayload,
} from "~/lib/chat";
import { levelLabel, statusLabel } from "~/lib/i18n";
import type { Send } from "~/lib/connection";
import { hint, body, errorText } from "./theme";
import { Button, Field, Row } from "./ui";
import { Sheet } from "./modal";
import { useConfirmation } from "~/lib/confirmation";
import { Markdown, Questions } from "./transcript";

interface Props {
  chat: ChatApi;
  send: Send;
}
type WorkspaceProps = Props & { host: string; unencrypted: boolean };
const providerErrors = {
  name: "providers.nameRequired",
  base_url: "providers.urlRequired",
  api_key: "providers.keyRequired",
  model: "providers.modelRequired",
  invalid: "providers.invalid",
} as const;

function Providers({
  chat,
  send,
  host,
  unencrypted,
  picker,
}: WorkspaceProps & { picker: ProviderListPayload }) {
  const { t } = useTranslation();
  const { providers, current } = picker;
  const [adding, setAdding] = useState(!providers.length);
  const [form, setForm] = useState<ProviderSavePayload>({
    name: "",
    base_url: "",
    model: "",
    api_key: "",
    protocol: "openai-compat",
  });
  const [errors, setErrors] = useState<(keyof typeof providerErrors)[]>([]);
  const close = chat.closeProviderPicker;
  function save() {
    const result = ProviderSaveSchema.safeParse(form);
    if (!result.success) {
      const fields = result.error.issues.map(({ path }) => {
        const field = path[0];
        return Object.hasOwn(providerErrors, field)
          ? (field as keyof typeof providerErrors)
          : "invalid";
      });
      setErrors([...new Set(fields)]);
      return;
    }
    if (send({ type: "provider_save", data: result.data })) close();
  }
  return (
    <Sheet
      testID="providers"
      title={adding ? t("providers.add") : t("providers.title")}
      close={close}
    >
      {adding ? (
        <>
          <Text className={hint}>{t("providers.storage", { host })}</Text>
          {unencrypted && (
            <Text className="text-sm text-amber-700 dark:text-amber-300">
              {t("providers.unencrypted")}
            </Text>
          )}
          {PROTOCOLS.map((protocol) => (
            <Row
              testID={`provider-protocol-${protocol}`}
              key={protocol}
              active={form.protocol === protocol}
              label={t(`providers.${protocol}`)}
              onPress={() => {
                setForm({ ...form, protocol });
              }}
            />
          ))}
          <Field
            testID="provider-name"
            label={t("providers.name")}
            value={form.name}
            onChangeText={(name) => {
              setForm({ ...form, name });
            }}
          />
          <Field
            testID="provider-url"
            label={t("providers.baseUrl")}
            placeholder="https://api.example.com/v1"
            value={form.base_url}
            onChangeText={(base_url) => {
              setForm({ ...form, base_url });
            }}
          />
          <Field
            testID="provider-model"
            label={t("providers.model")}
            value={form.model}
            onChangeText={(model) => {
              setForm({ ...form, model });
            }}
          />
          <Field
            testID="provider-key"
            label={t("providers.key")}
            secureTextEntry
            value={form.api_key}
            onChangeText={(api_key) => {
              setForm({ ...form, api_key });
            }}
          />
          {!!errors.length && (
            <Text className={errorText}>
              {errors.map((field) => t(providerErrors[field])).join("\n")}
            </Text>
          )}
          <Button
            testID="provider-save"
            primary
            label={t("providers.activate")}
            onPress={save}
            disabled={chat.state.connection !== "connected"}
          />
          {!!providers.length && (
            <Button
              testID="provider-back"
              label={t("providers.back")}
              onPress={() => {
                setAdding(false);
              }}
            />
          )}
        </>
      ) : (
        <>
          {providers.map((provider, index) => (
            <Row
              testID={`provider-${String(index)}`}
              key={index}
              label={provider.name}
              detail={provider.model + " · " + provider.base_url}
              active={index === current}
              onPress={() => {
                if (send({ type: "provider_select", data: { index } })) close();
              }}
            />
          ))}
          <Button
            testID="provider-add"
            primary
            label={t("providers.add")}
            onPress={() => {
              setAdding(true);
            }}
          />
        </>
      )}
    </Sheet>
  );
}
function Plan({
  plan,
  send,
  close,
}: {
  plan: PlanApprovalPayload;
  send: Send;
  close: () => void;
}) {
  const { t } = useTranslation();
  const { confirmation, confirm } = useConfirmation();
  const [feedback, setFeedback] = useState("");
  function choose(choice: "defer" | "yolo" | "manual" | "feedback") {
    if (
      send({
        type: "plan_approval_response",
        data: {
          id: plan.id,
          choice,
          feedback: choice === "feedback" ? feedback.trim() : undefined,
        },
      })
    )
      close();
  }
  async function approve() {
    const choice = await confirm({
      testID: "plan-auto",
      title: t("plan.confirm"),
      message: t("plan.warning"),
      action: t("plan.approve"),
      destructive: true,
    });
    if (choice === "confirm") choose("yolo");
  }
  return (
    <Sheet
      testID="plan"
      confirmation={confirmation}
      title={t("plan.title")}
      close={() => {
        choose("defer");
      }}
    >
      <Text selectable className={hint}>
        {plan.planPath}
      </Text>
      <Markdown text={plan.planContent} />
      <Button
        testID="plan-manual"
        primary
        label={t("plan.manual")}
        onPress={() => {
          choose("manual");
        }}
      />
      <Button
        testID="plan-skip-confirmations"
        label={t("plan.auto")}
        onPress={() => void approve()}
      />
      <Field
        testID="plan-feedback"
        label={t("plan.feedback")}
        multiline
        value={feedback}
        onChangeText={setFeedback}
      />
      <Button
        testID="plan-changes"
        label={t("plan.changes")}
        disabled={!feedback.trim()}
        onPress={() => {
          choose("feedback");
        }}
      />
      <Button
        testID="plan-defer"
        label={t("plan.defer")}
        onPress={() => {
          choose("defer");
        }}
      />
    </Sheet>
  );
}
export function Dialogs({
  chat,
  send,
  host,
  unencrypted,
  menu,
  close,
}: { menu: boolean; close: () => void } & WorkspaceProps) {
  const { t } = useTranslation();
  const { state: s } = chat;
  const [query, setQuery] = useState("");
  function act(message: ClientMessage, dismiss = close) {
    if (send(message)) dismiss();
  }
  function command(content: string, dismiss = close) {
    act({ type: "user_message", data: { content } }, dismiss);
  }
  if (s.projectTrust && s.connection === "connected")
    return (
      <Sheet testID="project-trust" title={t("workspace.trust")}>
        <Questions
          key={s.projectTrust.id}
          item={s.projectTrust}
          send={send}
          online
        />
      </Sheet>
    );
  if (s.planApproval && s.connection === "connected")
    return (
      <Plan
        key={s.planApproval.id}
        plan={s.planApproval}
        send={send}
        close={chat.closePlanApproval}
      />
    );
  if (s.providerPicker)
    return (
      <Providers
        picker={s.providerPicker}
        unencrypted={unencrypted}
        host={host}
        chat={chat}
        send={send}
      />
    );
  if (s.sessions)
    return (
      <Sheet
        testID="sessions"
        title={t("sessions.resume")}
        close={chat.closeSessions}
      >
        {!s.sessions.length && (
          <Text className={hint}>{t("sessions.empty")}</Text>
        )}
        {s.sessions.map(({ id, cwd, name, firstMessage, messageCount }) => (
          <Row
            testID={`session-${id}`}
            key={cwd + id}
            label={[name, displayMessage(firstMessage)].find(Boolean) ?? id}
            active={id === s.session}
            detail={`${t("sessions.messages", { count: messageCount })} · ${cwd}`}
            onPress={() => {
              command(
                "/resume " + JSON.stringify({ id, cwd }),
                chat.closeSessions,
              );
            }}
          />
        ))}
      </Sheet>
    );
  if (s.modelPicker) {
    const { status, models, current } = s.modelPicker;
    const dismiss = () => {
      setQuery("");
      chat.closeModelPicker();
    };
    return (
      <Sheet testID="models" title={t("models.choose")} close={dismiss}>
        <Field
          testID="model-search"
          label={t("models.search")}
          value={query}
          onChangeText={setQuery}
        />
        {!!query.trim() && (
          <Button
            testID="model-use"
            primary
            label={t("models.use", { model: query.trim() })}
            onPress={() => {
              act(
                { type: "model_select", data: { model: query.trim() } },
                dismiss,
              );
            }}
          />
        )}
        {status !== "ready" && (
          <Text className={hint}>{t(`models.${status}`)}</Text>
        )}
        {models
          .filter((m) =>
            m.id.toLowerCase().includes(query.trim().toLowerCase()),
          )
          .slice(0, 80)
          .map((m, index) => (
            <Row
              testID={`model-${String(index)}`}
              key={m.id}
              active={m.id === current}
              label={m.id}
              detail={m.name ?? undefined}
              onPress={() => {
                act({ type: "model_select", data: { model: m.id } }, dismiss);
              }}
            />
          ))}
      </Sheet>
    );
  }
  if (s.thinkingPicker)
    return (
      <Sheet
        testID="thinking"
        title={t("models.reasoning")}
        close={chat.closeThinkingPicker}
      >
        {s.thinkingPicker.levels.map((level) => (
          <Row
            testID={`thinking-${level}`}
            key={level}
            label={levelLabel(t, level)}
            active={level === s.thinkingPicker?.current}
            onPress={() => {
              command("/thinking " + level, chat.closeThinkingPicker);
            }}
          />
        ))}
      </Sheet>
    );
  if (s.tree)
    return (
      <Sheet
        testID="branches"
        title={t("sessions.branches")}
        close={chat.closeTree}
      >
        {!s.tree.length && (
          <Text className={hint}>{t("sessions.noBranches")}</Text>
        )}
        {s.tree.map((row) => (
          <Row
            testID={`branch-${row.id}`}
            key={row.id}
            label={"  ".repeat(Math.min(8, row.depth)) + row.label}
            detail={row.detail}
            active={row.current}
            onPress={() => {
              command(
                "/tree go " +
                  row.id +
                  (s.treeSummary === undefined
                    ? ""
                    : " --summary " + s.treeSummary),
                chat.closeTree,
              );
            }}
          />
        ))}
      </Sheet>
    );
  if (s.rewindPicker)
    return (
      <Rewind
        key={s.session}
        snapshots={s.rewindPicker}
        send={send}
        close={chat.closeRewindPicker}
      />
    );
  if (!menu) return null;
  return (
    <WorkspaceMenu
      key={s.session}
      chat={chat}
      host={host}
      act={act}
      command={command}
      close={close}
    />
  );
}

function Rewind({
  snapshots,
  send,
  close,
}: {
  snapshots: NonNullable<ChatApi["state"]["rewindPicker"]>;
  send: Send;
  close: () => void;
}) {
  const { t, i18n } = useTranslation();
  const { confirmation, confirm } = useConfirmation();
  async function restore(snapshotId: string) {
    const choice = await confirm({
      testID: "rewind",
      title: t("rewind.confirm"),
      message: t("rewind.warning"),
      alternative: {
        label: t("rewind.conversation"),
        testID: "rewind-conversation",
      },
      action: t("rewind.both"),
      destructive: true,
    });
    if (choice === "cancel") return;
    const action =
      choice === "alternative" ? "conversation_only" : "code_and_conversation";
    if (send({ type: "rewind_action", data: { snapshotId, action } })) close();
  }
  return (
    <Sheet
      testID="rewind-picker"
      confirmation={confirmation}
      title={t("rewind.restore")}
      close={close}
    >
      {!snapshots.length && <Text className={hint}>{t("rewind.empty")}</Text>}
      {snapshots.map((snapshot) => (
        <Row
          testID={`rewind-snapshot-${snapshot.id}`}
          key={snapshot.id}
          label={displayMessage(snapshot.userText) || t("rewind.checkpoint")}
          detail={
            t("rewind.files", { count: snapshot.fileCount }) +
            " · " +
            new Date(snapshot.timestamp).toLocaleString(i18n.language)
          }
          onPress={() => void restore(snapshot.id)}
        />
      ))}
    </Sheet>
  );
}

function WorkspaceMenu({
  chat,
  host,
  act,
  command,
  close,
}: {
  chat: ChatApi;
  host: string;
  act: (message: ClientMessage) => void;
  command: (content: string) => void;
  close: () => void;
}) {
  const { t } = useTranslation();
  const { state: s } = chat;
  const { confirmation, confirm } = useConfirmation();

  async function newSession() {
    const choice = await confirm({
      testID: "new-session",
      title: t("sessions.confirm"),
      message: t("sessions.warning"),
      action: t("common.continue"),
    });
    if (choice === "confirm") command("/clear");
  }

  async function selectMode(mode: (typeof modes)[number]) {
    if (mode === "bypassPermissions") {
      const choice = await confirm({
        testID: "bypass",
        title: t("permissions.confirm"),
        message: t("permissions.warning"),
        action: t("permissions.enable"),
        destructive: true,
      });
      if (choice !== "confirm") return;
    }
    act({ type: "set_permission_mode", data: { mode } });
  }
  return (
    <Sheet
      testID="workspace"
      confirmation={confirmation}
      title={t("workspace.title")}
      close={close}
    >
      <Text selectable className={hint}>
        {[host, s.cwd, s.session].filter(Boolean).join("\n")}
      </Text>
      <Row
        testID="workspace-providers"
        label={t("providers.title")}
        detail={s.provider || t("providers.setup")}
        onPress={() => {
          act({ type: "provider_list_request", data: {} });
        }}
      />
      <Row
        testID="workspace-models"
        label={t("models.title")}
        detail={s.model}
        onPress={() => {
          act({ type: "model_list_request", data: {} });
        }}
      />
      {!!s.thinkingLevels.length && (
        <Row
          testID="workspace-thinking"
          label={t("models.reasoning")}
          detail={levelLabel(t, s.thinkingLevel)}
          onPress={() => {
            close();
            chat.openThinkingPicker();
          }}
        />
      )}
      <Row
        testID="workspace-sessions"
        label={t("sessions.history")}
        onPress={() => {
          command("/resume");
        }}
      />
      <Row
        testID="workspace-branches"
        label={t("sessions.branches")}
        onPress={() => {
          command("/tree");
        }}
      />
      <Row
        testID="workspace-rewind"
        label={t("rewind.title")}
        onPress={() => {
          act({ type: "rewind_list_request", data: {} });
        }}
      />
      <Row
        testID="workspace-new-session"
        label={t("sessions.new")}
        onPress={() => void newSession()}
      />
      <Text className={`${body} font-bold`}>{t("permissions.title")}</Text>
      {modes.map((mode) => (
        <Row
          testID={`permission-mode-${mode}`}
          key={mode}
          label={t(`modes.${mode}`)}
          active={s.permissionMode === mode}
          onPress={() => void selectMode(mode)}
        />
      ))}
      <Text className={`${body} font-bold`}>{t("workspace.activity")}</Text>
      {s.usage && (
        <Text className={hint}>
          {t("workspace.usage", {
            used: s.usage.contextTokens,
            limit: s.usage.contextWindow,
            input: s.usage.inputTokens,
            output: s.usage.outputTokens,
          })}
        </Text>
      )}
      <Text className={hint}>
        {s.sandboxEnabled
          ? t("workspace.sandboxEnabled")
          : t("workspace.sandboxDisabled")}
      </Text>
      {s.todos?.tasks.map((task) => (
        <Text key={task.id} className={hint}>
          {task.subject} · {statusLabel(t, task.status)}
        </Text>
      ))}
      {s.backgroundTasks.map((task) => (
        <Text key={task.id} className={hint}>
          {task.name} · {statusLabel(t, task.status)}
        </Text>
      ))}
      {s.subagents.map((task) => (
        <Text key={task.toolCallId} className={hint}>
          {task.role} · {statusLabel(t, task.status)}
        </Text>
      ))}
      {s.teammates.map((task) => (
        <Text key={task.name} className={hint}>
          {task.name} · {statusLabel(t, task.status)}
        </Text>
      ))}
      {s.streaming && (
        <Button
          testID="workspace-background"
          label={t("workspace.background")}
          onPress={() => {
            act({ type: "background_shells", data: {} });
          }}
        />
      )}
    </Sheet>
  );
}
