import { useTranslation } from "react-i18next";
import type { RequestApp } from "#/lib/mcp-app-requests";
import { isDiffTool } from "@/tools/is-diff-tool";
import { AppCard } from "./app-card";
import { Code } from "./code";
import { argsPreview, formatArgs, splitThinking } from "#/lib/format";
import {
  ChevronDown,
  ChevronRight,
  Terminal,
  FileText,
  Brain,
  Check,
  ShieldCheck,
} from "lucide-react-native";
import {
  cloneElement,
  isValidElement,
  createContext,
  memo,
  use,
  useMemo,
  useState,
  type ReactNode,
} from "react";
import {
  ActivityIndicator,
  Pressable,
  Text,
  View,
  type TextStyle,
} from "react-native";
import { Renderer, useMarkdown } from "react-native-marked";

import {
  formatQuestionAnswer,
  withoutInternalBlocks,
  type AskUserItem,
  type ChatItem,
} from "~/lib/chat";
import type { Send } from "~/lib/connection";
import { body, errorText, hint, panel, MonoFont, usePalette } from "./theme";
import { Button, Field, Row } from "./ui";

const CodeContext = createContext<"heading" | "table" | "body">("body");

function InlineCode({ text, style }: { text: string; style?: TextStyle }) {
  const context = use(CodeContext);
  const fontFamily = use(MonoFont);
  return (
    <Text
      selectable
      style={{
        fontFamily,
        color: style?.color,
        textAlign: style?.textAlign,
        ...(context !== "heading" && { fontSize: 15, lineHeight: 24 }),
        ...(context === "body" && { backgroundColor: style?.backgroundColor }),
      }}
    >
      {text}
    </Text>
  );
}

class TranscriptRenderer extends Renderer {
  override heading(...args: Parameters<Renderer["heading"]>) {
    return (
      <CodeContext key={this.getKey()} value="heading">
        {super.heading(...args)}
      </CodeContext>
    );
  }
  override table(...args: Parameters<Renderer["table"]>) {
    return (
      <CodeContext key={this.getKey()} value="table">
        {super.table(...args)}
      </CodeContext>
    );
  }
  override codespan(text: string, style?: TextStyle) {
    return <InlineCode key={this.getKey()} text={text} style={style} />;
  }

  override code(text: string, language = "text") {
    return <Code key={this.getKey()} text={text} path={language} />;
  }
  override image(uri: string, alt?: string) {
    return this.text(alt?.trim() ? alt : uri);
  }
  override linkImage(href: string, _url: string, alt?: string) {
    return this.link(alt?.trim() ? alt : href, href);
  }
  override link(
    children: string | ReactNode[],
    href: string,
    style?: TextStyle,
    title?: string,
  ) {
    if (!/^https?:\/\//i.test(href)) return this.text(children);
    const link = super.link(children, href, style, title);
    return isValidElement<{ testID?: string }>(link)
      ? cloneElement(link, { testID: "markdown-link" })
      : link;
  }
}

export function Markdown({ text }: { text: string }) {
  const renderer = useMemo(() => new TranscriptRenderer(), []);
  const { dark, markdown } = usePalette();
  const content = useMarkdown(text, {
    renderer,
    colorScheme: dark ? "dark" : "light",
    theme: markdown,
    styles: {
      tableCell: { paddingHorizontal: 8, paddingVertical: 6 },
      paragraph: { paddingVertical: 4 },
      link: { fontStyle: "normal", textDecorationLine: "underline" },
    },
  });
  return <View>{content}</View>;
}

function Disclosure({
  testID,
  label,
  children,
  tool,
}: {
  testID: string;
  label: string;
  children: ReactNode;
  tool?: Extract<ChatItem, { kind: "tool" }>;
}) {
  const { t } = useTranslation();
  const { tint, muted } = usePalette();
  const fontFamily = use(MonoFont);
  const [open, setOpen] = useState(false);
  const preview = tool ? argsPreview(tool.args) : "";
  const path =
    !!preview &&
    (tool?.args?.file_path === preview || tool?.args?.path === preview);
  const Icon = !tool ? Brain : path ? FileText : Terminal;
  const Arrow = open ? ChevronDown : ChevronRight;
  const running = tool?.status === "running";
  const status = running
    ? t("status.running")
    : tool?.isError
      ? t("status.failed")
      : t("status.done");
  return (
    <View className={`${panel} px-4`}>
      <Pressable
        accessibilityRole="button"
        accessibilityState={{ expanded: open }}
        testID={testID}
        onPress={() => {
          setOpen((v) => !v);
        }}
        className="min-h-12 justify-center gap-1.5 py-3"
      >
        <View className="flex-row items-center gap-2">
          <Icon size={18} color={tint} />
          <Text
            numberOfLines={2}
            ellipsizeMode="middle"
            className="flex-1 text-sm font-semibold text-ink dark:text-slate-100"
          >
            {label}
          </Text>
          {tool && (
            <>
              {running && <ActivityIndicator color={tint} size="small" />}
              <Text
                className={
                  running
                    ? "text-sm text-ocean dark:text-accent"
                    : tool.isError
                      ? errorText
                      : "text-sm text-emerald-700 dark:text-emerald-300"
                }
              >
                {status}
              </Text>
            </>
          )}
          <Arrow size={16} color={muted} />
        </View>
        {!!preview && (
          <Text
            numberOfLines={path ? 1 : 2}
            ellipsizeMode={path ? "middle" : "tail"}
            style={{ fontFamily }}
            className={hint}
          >
            {preview}
          </Text>
        )}
      </Pressable>
      {open && <View className="gap-2 pb-4">{children}</View>}
    </View>
  );
}

export function Questions({
  item,
  send,
  online,
}: {
  item: AskUserItem;
  send: Send;
  online: boolean;
}) {
  const { t } = useTranslation();
  const [drafts, update] = useState(() =>
    item.questions.map(() => ({ selected: [] as string[], custom: "" })),
  );
  const answers = drafts.map((d) => formatQuestionAnswer(d.selected, d.custom));
  return (
    <View className={`${panel} gap-3 p-4`}>
      {item.questions.map((q, i) => {
        const draft = drafts[i];
        const patch = (changes: Partial<typeof draft>) => {
          update((all) =>
            all.map((d, j) => (j === i ? { ...d, ...changes } : d)),
          );
        };
        return (
          <View key={i} className="gap-2">
            <Text selectable className={`${body} font-semibold`}>
              {q.question}
            </Text>
            {q.options.map(({ label, description }, index) => {
              const selected = draft.selected.includes(label);
              return (
                <Row
                  testID={`question-${item.id}-${String(i)}-option-${String(index)}`}
                  key={label}
                  label={label}
                  active={selected}
                  detail={description}
                  onPress={() => {
                    patch({
                      selected: selected
                        ? draft.selected.filter((x) => x !== label)
                        : q.multiSelect
                          ? [...draft.selected, label]
                          : [label],
                      custom: q.multiSelect ? draft.custom : "",
                    });
                  }}
                />
              );
            })}
            {(!q.options.length || q.allowCustomAnswer) && (
              <Field
                testID={`question-${item.id}-${String(i)}-custom`}
                label={t("transcript.custom")}
                value={draft.custom}
                onChangeText={(custom) => {
                  patch({
                    custom,
                    selected: q.multiSelect ? draft.selected : [],
                  });
                }}
              />
            )}
          </View>
        );
      })}
      <Button
        testID={`questions-${item.id}-submit`}
        primary
        label={t("transcript.submit")}
        disabled={!online || !answers.every(Boolean)}
        onPress={() =>
          send({
            type: "ask_user_response",
            data: {
              id: item.id,
              answers: Object.fromEntries(
                item.questions.map((q, i) => [q.question, answers[i]]),
              ),
            },
          })
        }
      />
    </View>
  );
}

export const Message = memo(function Message({
  requestApp,
  item,
  send,
  online,
}: {
  requestApp: RequestApp;
  item: ChatItem;
  send: Send;
  online: boolean;
}) {
  const { t } = useTranslation();
  const { tint } = usePalette();
  const fontFamily = use(MonoFont);
  switch (item.kind) {
    case "user":
      return (
        <View className="max-w-[92%] self-end rounded-3xl rounded-br-md bg-sky-100 px-4 py-3 dark:bg-sky-900">
          <Text selectable className={body}>
            {item.content}
          </Text>
        </View>
      );
    case "assistant": {
      const content = withoutInternalBlocks(item.content, item.streaming);
      if (!content.trim()) return null;
      if (item.streaming)
        return (
          <Text selectable className={body}>
            {content}
          </Text>
        );
      const reply = splitThinking(content);
      return (
        <View className="gap-2">
          {!!reply.thinking && (
            <Disclosure
              testID={`reasoning-${item.id}`}
              label={t("transcript.reasoning")}
            >
              <Text selectable className={hint}>
                {reply.thinking}
              </Text>
            </Disclosure>
          )}
          <Markdown text={reply.body} />
        </View>
      );
    }
    case "system":
      return item.markdown ? (
        <Markdown text={item.content} />
      ) : (
        <Text selectable className={hint}>
          {item.content}
        </Text>
      );
    case "error":
      return (
        <Text selectable className={errorText}>
          {item.content}
        </Text>
      );
    case "done":
      return (
        <View className="flex-row items-center gap-2">
          <Check color={tint} size={15} />
          <Text className={`${hint} flex-1`}>
            {t("transcript.elapsed", { seconds: item.elapsed.toFixed(1) })}
          </Text>
        </View>
      );
    case "thinking": {
      const content = withoutInternalBlocks(item.content, !item.done);
      if (!content.trim()) return null;
      return (
        <Disclosure
          testID={`reasoning-${item.id}`}
          label={
            item.done ? t("transcript.reasoning") : t("transcript.thinking")
          }
        >
          <Text selectable className={hint}>
            {content}
          </Text>
        </Disclosure>
      );
    }
    case "tool":
      return (
        <>
          <Disclosure
            testID={`tool-${item.id}`}
            label={item.toolName}
            tool={item}
          >
            {item.args && <Code text={formatArgs(item.args)} path="json" />}
            {!!item.output &&
              (isDiffTool(item.toolName) ? (
                <Code text={item.output} path="diff" />
              ) : (
                <Text
                  selectable
                  style={{ fontFamily }}
                  className={`text-sm leading-5 ${item.isError ? errorText : "text-ink dark:text-white"}`}
                >
                  {item.output}
                </Text>
              ))}
          </Disclosure>
          {item.mcpApp && (
            <AppCard
              key={item.toolId}
              app={item.mcpApp}
              appId={item.toolId}
              requestApp={requestApp}
              send={send}
              online={online}
            />
          )}
        </>
      );
    case "askUser":
      return item.status === "pending" ? (
        <Questions item={item} send={send} online={online} />
      ) : (
        <Text className={hint}>
          {item.status === "answered"
            ? item.selection
              ? t("transcript.selection", { selection: item.selection })
              : t("transcript.answered")
            : t("transcript.closed")}
        </Text>
      );
    case "permission": {
      if (item.responded)
        return (
          <Text className={hint}>
            {item.toolName} ·{" "}
            {item.response === null
              ? t("permissions.closed")
              : item.response === "allow"
                ? t("permissions.once")
                : item.response === "allowAlways"
                  ? t("permissions.saved")
                  : t("permissions.denied")}
          </Text>
        );
      return (
        <View className={`${panel} gap-3 p-4`}>
          <View className="flex-row items-center gap-2">
            <ShieldCheck color={tint} size={22} />
            <Text className={`${body} flex-1 font-bold`}>
              {t("permissions.request", { tool: item.toolName })}
            </Text>
          </View>
          <Text
            selectable
            style={{ fontFamily }}
            className="rounded-xl bg-paper p-3 text-sm leading-5 text-ink dark:bg-night dark:text-slate-100"
          >
            {item.description}
          </Text>
          <Button
            testID={`permission-${item.id}-allow`}
            label={t("permissions.allow")}
            primary
            disabled={!online}
            onPress={() =>
              send({
                type: "permission_response",
                data: { id: item.id, response: "allow" },
              })
            }
          />
          {!!item.rememberPatterns?.length && (
            <>
              <Text selectable className={hint}>
                {item.rememberPatterns.join("\n")}
              </Text>
              <Button
                testID={`permission-${item.id}-always`}
                label={t("permissions.always")}
                disabled={!online}
                onPress={() =>
                  send({
                    type: "permission_response",
                    data: { id: item.id, response: "allowAlways" },
                  })
                }
              />
            </>
          )}
          <Button
            testID={`permission-${item.id}-deny`}
            label={t("permissions.deny")}
            disabled={!online}
            onPress={() =>
              send({
                type: "permission_response",
                data: { id: item.id, response: "deny" },
              })
            }
          />
        </View>
      );
    }
  }
});
