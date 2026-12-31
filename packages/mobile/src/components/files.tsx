import { useTranslation } from "react-i18next";
import {
  ArrowLeft,
  AtSign,
  Eye,
  FilePlus2,
  FileText,
  Folder,
  FolderOpen,
  Pencil,
  RefreshCw,
  Save,
  X,
} from "lucide-react-native";
import { use, useMemo, useState } from "react";
import {
  ActivityIndicator,
  FlatList,
  Pressable,
  ScrollView,
  Text,
  TextInput,
  View,
} from "react-native";
import { KeyboardAvoidingView } from "react-native-keyboard-controller";
import { SafeAreaView } from "react-native-safe-area-context";
import type { Entry, RequestFile } from "~/lib/workspace";
import { Code, CodeTokens } from "./code";
import {
  body,
  errorText,
  hint,
  singleLine,
  MonoFont,
  usePalette,
} from "./theme";
import { useConfirmation } from "~/lib/confirmation";
import { DialogModal } from "./modal";
import { Action, Button, Field } from "./ui";

interface Document {
  path: string;
  version: string;
  saved: string;
  draft: string;
}
interface Props {
  request: RequestFile;
  online: boolean;
  mention: (path: string) => void;
}

function joinPath(folder: string, name: string) {
  return folder ? folder + "/" + name : name;
}

export function Files({ request, online, mention }: Props) {
  const { t } = useTranslation();
  const { tint, muted } = usePalette();
  const fontFamily = use(MonoFont);
  const { confirmation, confirm } = useConfirmation();
  const [visible, setVisible] = useState(false);
  const [busy, setBusy] = useState(false);
  const [folder, setFolder] = useState("");
  const [entries, setEntries] = useState<Entry[]>([]);
  const [query, setQuery] = useState("");
  const [doc, setDoc] = useState<Document>();
  const [editing, setEditing] = useState(false);
  const [name, setName] = useState<string>();
  const [error, setError] = useState("");
  const dirty = doc && (doc.draft !== doc.saved || !doc.version);
  const filtered = useMemo(
    () =>
      entries.filter((item) =>
        item.name.toLowerCase().includes(query.toLowerCase()),
      ),
    [entries, query],
  );

  async function run(task: () => Promise<void>) {
    setBusy(true);
    setError("");
    try {
      await task();
    } catch (e) {
      setError(e instanceof Error ? e.message : t("files.failed"));
    } finally {
      setBusy(false);
    }
  }

  function list(path: string) {
    void run(async () => {
      const result = await request({ op: "list", path });
      if (result.op !== "list") return;
      setEntries(
        result.entries.sort(
          (a, b) =>
            Number(b.directory) - Number(a.directory) ||
            a.name.localeCompare(b.name),
        ),
      );
      setFolder(path);
      setQuery("");
    });
  }

  function read(path: string) {
    void run(async () => {
      const result = await request({ op: "read", path });
      if (result.op !== "read") return;
      setDoc({
        path,
        version: result.version,
        saved: result.content,
        draft: result.content,
      });
      setEditing(false);
    });
  }

  function save(file: Document) {
    void run(async () => {
      const result = await request({
        op: "save",
        path: file.path,
        version: file.version,
        content: file.draft,
      });
      if (result.op !== "save") return;
      setDoc({ ...file, version: result.version, saved: file.draft });
      setName(undefined);
      setEditing(false);
    });
  }

  async function discard(action: () => void) {
    if (dirty) {
      const choice = await confirm({
        testID: "files-discard",
        title: t("files.confirmDiscard"),
        message: doc.path,
        action: t("files.discard"),
        destructive: true,
      });
      if (choice !== "confirm") return;
    }
    action();
  }

  function close() {
    setVisible(false);
    setDoc(undefined);
    setError("");
    setName(undefined);
  }
  function back() {
    if (busy) return;
    if (name !== undefined) {
      setName(undefined);
      setError("");
      return;
    }
    if (doc) {
      void discard(() => {
        setDoc(undefined);
        list(folder);
      });
      return;
    }
    if (folder) list(folder.split("/").slice(0, -1).join("/"));
    else close();
  }
  function newFile() {
    if (busy || (doc && !online)) return;
    if (
      !name?.trim() ||
      /[\\/:\0]/.test(name) ||
      name === "." ||
      name === ".."
    ) {
      setError(t("files.invalidName"));
      return;
    }
    const path = joinPath(folder, name);
    if (entries.some((entry) => entry.name === name)) {
      setError(t("files.conflict"));
      return;
    }
    if (doc) {
      save({ ...doc, path, version: "" });
      return;
    }
    setName(undefined);
    setError("");
    setDoc({ path, version: "", saved: "", draft: "" });
    setEditing(true);
  }
  const reload = () => {
    if (doc)
      void discard(() => {
        read(doc.path);
      });
    else list(folder);
  };
  return (
    <>
      <Action
        testID="files-open"
        label={t("files.title")}
        icon={FolderOpen}
        disabled={!online}
        onPress={() => {
          setVisible(true);
          list(folder);
        }}
      />
      {visible && (
        <DialogModal confirmation={confirmation} close={back}>
          <SafeAreaView
            testID="files"
            className="flex-1 bg-paper dark:bg-night"
          >
            <KeyboardAvoidingView behavior="padding" style={{ flex: 1 }}>
              <View className="flex-row items-center px-2">
                <Action
                  testID="files-back"
                  label={t("common.back")}
                  icon={ArrowLeft}
                  disabled={busy}
                  onPress={back}
                />
                <Text
                  className={`${body} flex-1 font-semibold`}
                  numberOfLines={doc || folder ? 1 : undefined}
                  ellipsizeMode="head"
                >
                  {doc?.path ?? (folder || t("files.title"))}
                </Text>
                {busy ? (
                  <ActivityIndicator />
                ) : (
                  <>
                    {name === undefined && (
                      <>
                        <Action
                          testID="files-refresh"
                          label={t("common.refresh")}
                          icon={RefreshCw}
                          onPress={reload}
                          disabled={!online || (!!doc && !doc.version)}
                        />
                        <Action
                          testID={doc ? "files-copy" : "files-new"}
                          label={doc ? t("files.copy") : t("files.new")}
                          icon={FilePlus2}
                          onPress={() => {
                            setName("");
                            setError("");
                          }}
                        />
                      </>
                    )}
                    <Action
                      testID="files-close"
                      label={t("files.close")}
                      icon={X}
                      onPress={() => {
                        void discard(close);
                      }}
                    />
                  </>
                )}
              </View>
              {!online && (
                <Text className={`${hint} px-4 pb-2`}>
                  {t("files.reconnect")}
                </Text>
              )}
              {!!error && (
                <Text selectable className={`${errorText} px-4 pb-2`}>
                  {error}
                </Text>
              )}
              {name !== undefined ? (
                <ScrollView
                  keyboardShouldPersistTaps="handled"
                  contentContainerStyle={{ gap: 12, padding: 16 }}
                >
                  <Field
                    testID="files-name"
                    label={doc ? t("files.copyName") : t("files.name")}
                    placeholder="example.ts"
                    style={{ fontFamily }}
                    onSubmitEditing={newFile}
                    returnKeyType="done"
                    value={name}
                    onChangeText={setName}
                    autoFocus
                    editable={!busy}
                  />
                  <Button
                    testID={doc ? "files-save-copy" : "files-create"}
                    primary
                    label={doc ? t("files.copy") : t("files.create")}
                    disabled={busy || !name.trim() || (!!doc && !online)}
                    onPress={newFile}
                  />
                  <Button
                    testID="files-cancel"
                    label={t("common.cancel")}
                    onPress={back}
                    disabled={busy}
                  />
                </ScrollView>
              ) : doc ? (
                <>
                  <View className="flex-row flex-wrap items-center px-3">
                    <Text className={`${hint} min-w-20 flex-1`}>
                      {dirty ? t("files.unsaved") : t("files.saved")}
                    </Text>
                    <View className="ml-auto flex-row items-center">
                      <Action
                        testID="files-mention"
                        label={t("files.mention")}
                        disabled={!!dirty || busy}
                        icon={AtSign}
                        onPress={() => {
                          mention(doc.path);
                          close();
                        }}
                      />
                      <Action
                        testID={editing ? "files-preview" : "files-edit"}
                        label={editing ? t("files.preview") : t("files.edit")}
                        icon={editing ? Eye : Pencil}
                        disabled={busy}
                        onPress={() => {
                          setEditing(!editing);
                        }}
                      />
                      <Button
                        testID="files-save"
                        label={t("common.save")}
                        primary
                        icon={Save}
                        disabled={!dirty || busy || !online}
                        onPress={() => {
                          save(doc);
                        }}
                      />
                    </View>
                  </View>
                  {editing ? (
                    <TextInput
                      accessibilityLabel={t("files.contents")}
                      testID="files-contents"
                      multiline
                      autoCapitalize="none"
                      autoCorrect={false}
                      spellCheck={false}
                      textAlignVertical="top"
                      editable={!busy}
                      style={{ fontFamily }}
                      selectionColor={tint}
                      className="m-3 flex-1 rounded-2xl border border-slate-200 bg-white p-4 text-sm leading-5 text-ink dark:border-slate-700 dark:bg-slab dark:text-slate-100"
                      onChangeText={(draft) => {
                        setDoc({ ...doc, draft });
                      }}
                    >
                      <Text style={{ fontFamily }}>
                        <CodeTokens text={doc.draft} path={doc.path} />
                      </Text>
                    </TextInput>
                  ) : (
                    <ScrollView contentContainerStyle={{ padding: 12 }}>
                      <Code text={doc.draft} path={doc.path} />
                    </ScrollView>
                  )}
                </>
              ) : (
                <FlatList
                  data={filtered}
                  keyExtractor={(item) => item.name}
                  keyboardShouldPersistTaps="handled"
                  keyboardDismissMode="on-drag"
                  contentContainerStyle={{
                    paddingHorizontal: 16,
                    paddingBottom: 20,
                  }}
                  ListHeaderComponent={
                    <TextInput
                      accessibilityLabel={t("files.filter")}
                      testID="files-filter"
                      placeholder={t("files.filterPlaceholder")}
                      placeholderTextColor={muted}
                      textAlignVertical="center"
                      value={query}
                      onChangeText={setQuery}
                      autoCorrect={false}
                      autoCapitalize="none"
                      className={`${singleLine} my-2 rounded-xl bg-white px-4 text-ink dark:bg-slab dark:text-white`}
                    />
                  }
                  ListEmptyComponent={
                    !busy && !error ? (
                      <Text className={`${hint} py-6 text-center`}>
                        {query ? t("files.noMatches") : t("files.empty")}
                      </Text>
                    ) : undefined
                  }
                  renderItem={({ item, index }) => {
                    const Icon = item.directory ? Folder : FileText;
                    const path = joinPath(folder, item.name);
                    return (
                      <Pressable
                        accessibilityRole="button"
                        testID={`files-entry-${String(index)}`}
                        disabled={busy || !online}
                        onPress={() => {
                          if (item.directory) list(path);
                          else read(path);
                        }}
                        className="min-h-14 flex-row items-center gap-3 border-b border-slate-200 px-2 active:opacity-50 dark:border-slate-800"
                      >
                        <Icon size={20} color={item.directory ? tint : muted} />
                        <Text numberOfLines={2} className={`${body} flex-1`}>
                          {item.name}
                        </Text>
                      </Pressable>
                    );
                  }}
                />
              )}
            </KeyboardAvoidingView>
          </SafeAreaView>
        </DialogModal>
      )}
    </>
  );
}
