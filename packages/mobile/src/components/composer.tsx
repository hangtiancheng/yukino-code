import { useTranslation } from "react-i18next";
import { FILE_COMPLETE_DEBOUNCE_MS } from "#/constants";
import { formatAtMention } from "@/conversation/mention";
import { randomUUID } from "expo-crypto";
import { draftContent } from "~/lib/attachments";
import { useImageAttachments } from "~/lib/use-image-attachments";
import { ImageAttachments } from "./image-attachments";
import {
  ArrowUp,
  ImagePlus,
  Square,
  Slash,
  History,
} from "lucide-react-native";
import { useEffect, useRef, useState } from "react";
import {
  ActivityIndicator,
  ScrollView,
  Text,
  TextInput,
  type TextInputInstance,
  View,
} from "react-native";
import {
  type ChatApi,
  isPendingRequest,
  withoutInternalBlocks,
} from "~/lib/chat";
import type { Send } from "~/lib/connection";
import type { RequestFile } from "~/lib/workspace";
import { Files } from "./files";
import { hint, errorText, panel, usePalette } from "./theme";
import { Action, Row } from "./ui";

export function Composer({
  chat,
  send,
  requestFile,
  onSent,
}: {
  chat: ChatApi;
  send: Send;
  requestFile: RequestFile;
  onSent: () => void;
}) {
  const { t } = useTranslation();
  const input = useRef<TextInputInstance>(null);
  const { muted, danger } = usePalette();
  const { state: s } = chat;
  const [text, setText] = useState(() =>
    withoutInternalBlocks(s.prefill.content),
  );
  const [revision, setRevision] = useState(s.prefill.revision);
  if (revision !== s.prefill.revision) {
    setRevision(s.prefill.revision);
    setText(withoutInternalBlocks(s.prefill.content));
  }
  const { images, setImages, attach, notice, setNotice, remaining } =
    useImageAttachments(chat, send);
  const previous = useRef<{
    content: string;
    session: string;
    text: string;
    images: typeof images;
  } | null>(null);
  const [request, setRequest] = useState<{ query: string; id: string }>();
  const online = s.connection === "connected";
  const pending = s.items.some(isPendingRequest);
  const blocked = !online || pending;
  const content = draftContent(text, images);
  const canSend = !blocked && !!content;
  const query = /^\s*[!/]/.test(text)
    ? undefined
    : /(?:^|\s)@([^\s]*)$/u.exec(text)?.[1];
  const commands = /^\/\S*$/.test(text)
    ? s.commands
        .filter((c) => c.name.replace(/^\//, "").startsWith(text.slice(1)))
        .slice(0, 8)
    : [];
  useEffect(() => {
    if (query === undefined || !online) return;
    const timer = setTimeout(() => {
      const requestId = randomUUID();
      setRequest({ query, id: requestId });
      send({ type: "file_complete_request", data: { requestId, query } });
    }, FILE_COMPLETE_DEBOUNCE_MS);
    return () => {
      clearTimeout(timer);
    };
  }, [online, query, send]);
  function insert(value: string) {
    setText(value);
    input.current?.focus();
  }
  function submit() {
    if (!canSend) return;
    if (!send({ type: "user_message", data: { content } })) {
      setNotice(t("composer.disconnected"));
      return;
    }
    previous.current = { content, session: s.session, text, images };
    chat.appendHistory(content);
    setImages([]);
    setText("");
    setNotice("");
    onSent();
  }
  const files =
    request &&
    query === request.query &&
    s.fileMatches?.requestId === request.id
      ? s.fileMatches.matches.slice(0, 8)
      : [];
  return (
    <View className="gap-2 px-2 pb-2">
      {s.streaming && (
        <View className="flex-row items-center gap-2 px-2">
          <ActivityIndicator size="small" />
          <Text numberOfLines={2} className={`${hint} flex-1`}>
            {pending ? t("composer.awaiting") : t("composer.working")}{" "}
            {s.steering.concat(s.followUps).join(" · ")}
          </Text>
        </View>
      )}
      {!!notice && <Text className={errorText}>{notice}</Text>}
      {(!!commands.length || !!files.length) && (
        <ScrollView
          keyboardShouldPersistTaps="handled"
          style={{ maxHeight: 200 }}
          showsVerticalScrollIndicator={false}
          contentContainerStyle={{ padding: 4 }}
          className="rounded-2xl border border-slate-200 bg-white dark:border-slate-700 dark:bg-slab"
        >
          {commands.map((c) => (
            <Row
              testID={`command-${c.name.replace(/^\//, "")}`}
              suggestion
              key={c.name}
              label={"/" + c.name.replace(/^\//, "")}
              detail={c.description}
              onPress={() => {
                insert("/" + c.name.replace(/^\//, "") + " ");
              }}
            />
          ))}
          {files.map((file, index) => (
            <Row
              testID={`mention-${String(index)}`}
              suggestion
              key={file}
              label={file}
              onPress={() => {
                insert(
                  text.slice(0, text.lastIndexOf("@")) +
                    formatAtMention(file) +
                    " ",
                );
              }}
            />
          ))}
        </ScrollView>
      )}
      <View className={`${panel} px-1 pt-1`}>
        <ImageAttachments images={images} setImages={setImages} />
        <TextInput
          ref={input}
          accessibilityLabel={t("composer.message")}
          accessibilityHint={t("composer.hint")}
          testID="composer-message"
          multiline
          placeholder={
            pending
              ? t("composer.reply")
              : s.streaming
                ? t("composer.followUp")
                : t("composer.placeholder")
          }
          placeholderTextColor={muted}
          className="mx-3 max-h-36 min-h-12 py-3 text-base text-ink dark:text-white"
          value={text}
          onChangeText={setText}
        />
        <View className="flex-row items-center">
          <Action
            testID="composer-attach"
            label={t("composer.attach")}
            icon={ImagePlus}
            onPress={() => void attach()}
            disabled={blocked || remaining <= 0}
          />
          <Files
            request={requestFile}
            online={online}
            mention={(path) => {
              setText(
                (draft) =>
                  (draft ? draft + " " : "") + formatAtMention(path) + " ",
              );
            }}
          />
          <Action
            testID="composer-commands"
            label={t("composer.commands")}
            icon={Slash}
            onPress={() => {
              insert("/");
            }}
            disabled={!!text || blocked}
          />
          <Action
            testID="composer-previous"
            label={t("composer.previous")}
            icon={History}
            onPress={() => {
              const last = s.history.at(-1);
              const draft = previous.current;
              if (draft?.session === s.session && draft.content === last) {
                setImages(draft.images);
                insert(draft.text);
              } else {
                insert(withoutInternalBlocks(last ?? ""));
              }
            }}
            disabled={!!text || !!images.length || !s.history.length}
          />
          <View className="flex-1" />
          {s.streaming && (
            <Action
              testID="composer-stop"
              label={t("composer.stop")}
              icon={Square}
              color={danger}
              disabled={!online}
              onPress={() => send({ type: "cancel", data: null })}
            />
          )}
          <View
            className={`mb-1 rounded-full ${!canSend ? "bg-slate-200 dark:bg-slate-700" : "bg-accent"}`}
          >
            <Action
              testID="composer-send"
              icon={ArrowUp}
              color={!canSend ? muted : "#101a2a"}
              label={t("common.send")}
              onPress={submit}
              disabled={!canSend}
            />
          </View>
        </View>
      </View>
    </View>
  );
}
