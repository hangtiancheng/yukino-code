import { shikiToMonaco } from "@shikijs/monaco";
import type { TFunction } from "i18next";
import * as monaco from "monaco-editor/editor/editor.api.js";
import EditorWorker from "monaco-editor/editor/editor.worker.js?worker";
import "monaco-editor/editor/contrib/clipboard/browser/clipboard.js";
import "monaco-editor/editor/contrib/contextmenu/browser/contextmenu.js";
import "monaco-editor/editor/contrib/find/browser/findController.js";
import "monaco-editor/editor/contrib/linesOperations/browser/linesOperations.js";
import "monaco-editor/editor/contrib/multicursor/browser/multicursor.js";
import "monaco-editor/editor/contrib/toggleTabFocusMode/browser/toggleTabFocusMode.js";
import "monaco-editor/editor/standalone/browser/quickAccess/standaloneGotoLineQuickAccess.js";
import "monaco-editor/features/codicon/register.js";
import { useLayoutEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { bundledLanguagesInfo, createHighlighter } from "shiki";
import { createJavaScriptRegexEngine } from "shiki/engine/javascript";

import { editorThemes } from "./editor-themes";
import { fileLanguage, fileLanguages } from "./file-language";

self.MonacoEnvironment = {
  getWorker: () => new EditorWorker(),
};

const highlighter = await createHighlighter({
  themes: [...(await editorThemes())],
  langs: fileLanguages,
  engine: createJavaScriptRegexEngine({ forgiving: true }),
});
for (const id of fileLanguages) {
  monaco.languages.register({ id });
}
shikiToMonaco(highlighter, monaco);

const options: monaco.editor.IStandaloneEditorConstructionOptions = {
  automaticLayout: true,
  fontSize: 13,
  lineHeight: 22,
  fontFamily: '"SF Mono", Menlo, Consolas, monospace',
  minimap: { enabled: false },
  scrollBeyondLastLine: false,
  padding: { top: 12, bottom: 12 },
  wordWrap: "on",
  lineNumbersMinChars: 3,
  lineDecorationsWidth: 12,
  glyphMargin: false,
  folding: false,
  quickSuggestions: false,
  wordBasedSuggestions: "off",
  renderLineHighlight: "line",
  overviewRulerLanes: 0,
  overviewRulerBorder: false,
  hideCursorInOverviewRuler: true,
  scrollbar: {
    verticalScrollbarSize: 8,
    horizontalScrollbarSize: 8,
    verticalSliderSize: 6,
    horizontalSliderSize: 6,
    useShadows: false,
    alwaysConsumeMouseWheel: false,
  },
};

interface OpenModel {
  text: monaco.editor.ITextModel;
  value: string;
  viewState?: monaco.editor.ICodeEditorViewState | null;
}

function addMenuActions(
  t: TFunction,
  editor: monaco.editor.IStandaloneCodeEditor,
) {
  const actions = [
    {
      id: "undo",
      label: t("editor.undo"),
      group: "1_edit",
      order: 1,
      writable: true,
    },
    {
      id: "redo",
      label: t("editor.redo"),
      group: "1_edit",
      order: 2,
      writable: true,
    },
    {
      id: "actions.find",
      label: t("editor.find"),
      group: "2_search",
      order: 1,
    },
    {
      id: "editor.action.startFindReplaceAction",
      label: t("editor.replace"),
      group: "2_search",
      order: 2,
      writable: true,
    },
    {
      id: "editor.action.gotoLine",
      label: t("editor.goToLine"),
      group: "2_search",
      order: 3,
    },
    {
      id: "editor.action.selectAll",
      label: t("editor.selectAll"),
      group: "9_cutcopypaste",
      order: 5,
    },
  ];
  return actions.map(({ id, label, group, order, writable }) =>
    editor.addAction({
      id: `yukino.menu.${id}`,
      label,
      contextMenuGroupId: group,
      contextMenuOrder: order,
      precondition: writable ? "!editorReadonly" : undefined,
      run: (code) => {
        code.focus();
        code.trigger("contextmenu", id, undefined);
      },
    }),
  );
}

export default function MonacoSurface({
  path,
  openPaths,
  value,
  baseline,
  dark,
  deleted,
  onChange,
  onSave,
}: {
  path: string;
  openPaths: string[];
  value: string;
  baseline?: string;
  dark: boolean;
  deleted: boolean;
  onChange: (path: string, value: string) => void;
  onSave: () => void;
}): React.JSX.Element {
  const { t } = useTranslation();

  const diff = baseline !== undefined;
  const container = useRef<HTMLDivElement>(null);
  const models = useRef(new Map<string, OpenModel>());
  const mounted = useRef<{
    code: monaco.editor.IStandaloneCodeEditor;
    diff: monaco.editor.IStandaloneDiffEditor | null;
    original: monaco.editor.ITextModel | null;
    baseline: string;
    comparisonModel: monaco.editor.IDiffEditorViewModel | null;
    current: OpenModel | null;
  } | null>(null);
  const latest = useRef({ onChange, onSave, path });
  const syncing = useRef(false);
  const [position, setPosition] = useState({ lineNumber: 1, column: 1 });
  const language = fileLanguage(path);
  const languageLabel =
    bundledLanguagesInfo.find(({ id }) => id === language)?.name ??
    t("editor.plainText");

  useLayoutEffect(() => {
    latest.current = { onChange, onSave, path };
  }, [onChange, onSave, path]);

  useLayoutEffect(() => {
    monaco.editor.setTheme(dark ? "catppuccin-mocha" : "catppuccin-latte");
  }, [dark]);

  useLayoutEffect(() => {
    const element = container.current;
    if (!element) {
      return;
    }
    const comparison = diff
      ? monaco.editor.createDiffEditor(element, {
          ...options,
          renderSideBySide: false,
          compactMode: true,
          renderOverviewRuler: false,
          renderMarginRevertIcon: false,
          renderGutterMenu: false,
        })
      : null;
    const code =
      comparison?.getModifiedEditor() ??
      monaco.editor.create(element, { ...options, model: null });
    const original = comparison
      ? monaco.editor.createModel("", "plaintext")
      : null;
    const surface: NonNullable<typeof mounted.current> = {
      code,
      diff: comparison,
      original,
      baseline: "",
      comparisonModel: null,
      current: null,
    };
    mounted.current = surface;

    code.onDidChangeCursorPosition(({ position }) => {
      setPosition(position);
    });
    code.onDidChangeModelContent(() => {
      if (!syncing.current && surface.current) {
        const value = surface.current.text.getValue(undefined, true);
        surface.current.value = value;
        latest.current.onChange(latest.current.path, value);
      }
    });
    return () => {
      if (mounted.current?.current) {
        mounted.current.current.viewState = code.saveViewState();
      }
      mounted.current = null;
      if (comparison) {
        comparison.setModel(null);
        surface.comparisonModel?.dispose();
        comparison.dispose();
        original?.dispose();
      } else {
        code.dispose();
      }
    };
  }, [diff]);
  useLayoutEffect(() => {
    const surface = mounted.current;
    if (!surface) {
      return;
    }
    const { code } = surface;
    const actions = addMenuActions(t, code);
    const originalEditor = surface.diff?.getOriginalEditor();
    if (originalEditor) {
      actions.push(...addMenuActions(t, originalEditor));
    }
    actions.push(
      code.addAction({
        id: "yukino.save",
        label: t("editor.saveFile"),
        precondition: "!editorReadonly",
        contextMenuGroupId: "11_file",
        run: () => {
          latest.current.onSave();
        },
      }),
    );

    return () => {
      for (const action of actions) {
        action.dispose();
      }
    };
  }, [diff, t]);

  useLayoutEffect(() => {
    const surface = mounted.current;
    if (!surface) {
      return;
    }
    const { code, original } = surface;
    let model = models.current.get(path);
    if (!model) {
      model = {
        text: monaco.editor.createModel(value, language ?? "plaintext"),
        value,
      };
      models.current.set(path, model);
    }
    if (model.value !== value) {
      model.value = value;
      syncing.current = true;
      try {
        model.text.setValue(value);
      } finally {
        syncing.current = false;
      }
    }
    if (original && baseline !== undefined) {
      if (original.getLanguageId() !== (language ?? "plaintext")) {
        monaco.editor.setModelLanguage(original, language ?? "plaintext");
      }
      if (surface.baseline !== baseline) {
        surface.baseline = baseline;
        original.setValue(baseline);
      }
    }

    if (surface.current !== model) {
      if (surface.current) {
        surface.current.viewState = code.saveViewState();
      }
      surface.current = model;
      if (surface.diff && original) {
        const previous = surface.comparisonModel;
        surface.comparisonModel = surface.diff.createViewModel({
          original,
          modified: model.text,
        });
        surface.diff.setModel(surface.comparisonModel);
        previous?.dispose();
      } else {
        code.setModel(model.text);
      }
      if (model.viewState) {
        code.restoreViewState(model.viewState);
      }
    }
  }, [path, value, baseline, diff, language]);

  useLayoutEffect(() => {
    mounted.current?.code.updateOptions({
      readOnly: deleted,
      ariaLabel: t("editor.ariaLabel", { path }),
    });
  }, [deleted, path, diff, t]);

  useLayoutEffect(() => {
    for (const [name, model] of models.current) {
      if (!openPaths.includes(name)) {
        model.text.dispose();
        models.current.delete(name);
      }
    }
  }, [openPaths]);

  useLayoutEffect(() => {
    const openModels = models.current;
    return () => {
      for (const { text } of openModels.values()) {
        text.dispose();
      }
      openModels.clear();
    };
  }, []);

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div
        ref={container}
        className="min-h-0 w-full flex-1 [&_.monaco-scrollable-element>.scrollbar>.slider]:rounded-[6px]"
      />
      <div className="editor-status">
        <span className="mr-auto truncate">
          {deleted
            ? t("editor.deleted")
            : diff
              ? t("editor.changes")
              : languageLabel}
        </span>
        <span className="shrink-0 tabular-nums">
          {t("editor.position", {
            line: position.lineNumber,
            column: position.column,
          })}
        </span>
        <span className="shrink-0">UTF-8</span>
      </div>
    </div>
  );
}
