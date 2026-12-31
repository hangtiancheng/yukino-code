import { Button } from "@renderer/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "@renderer/components/ui/dialog";
import { Spinner } from "@renderer/components/ui/spinner";
import {
  shortcutKeys,
  shortcutLabel,
} from "@renderer/lib/application-shortcuts";
import { subscribeBridgeEvents } from "@renderer/lib/bridge-events";
import { folderName } from "@renderer/lib/utils";
import { i18n } from "@shared/i18n";
import type {
  FileChange,
  FileEntry,
  FileSnapshot,
  WorkspaceSnapshot,
} from "@shared/workspace-types";
import { useVirtualizer } from "@tanstack/react-virtual";
import {
  ChevronDownIcon,
  ChevronRightIcon,
  FileCode2Icon,
  FileDiffIcon,
  FilesIcon,
  FolderOpenIcon,
  GitBranchIcon,
  Maximize2Icon,
  Minimize2Icon,
  PanelLeftIcon,
  RefreshCwIcon,
  SaveIcon,
  TerminalIcon,
  XIcon,
  RadioIcon,
} from "lucide-react";
import {
  memo,
  lazy,
  Suspense,
  useCallback,
  useEffect,
  useImperativeHandle,
  useMemo,
  useLayoutEffect,
  useRef,
  useState,
  type Ref,
} from "react";
import { useTranslation } from "react-i18next";
import { Group, Panel, Separator, type Layout } from "react-resizable-panels";
import { toast } from "sonner";

import { FileIcon, FileIconDefinitions } from "./file-icon";

const MonacoSurface = lazy(() => import("./monaco-surface"));
const TerminalPanel = lazy(() => import("./terminal-panel"));
interface Tab {
  file: FileSnapshot;
  value: string;
  conflict: boolean;
}
const errorText = (error: unknown): string =>
  error instanceof Error ? error.message : String(error);

const EXPLORER_WIDTH = "yukino.explorer-width";
const MIN_EXPLORER_WIDTH = 112;
const MAX_EXPLORER_WIDTH = 420;

const TERMINAL_HEIGHT = "yukino.terminal-height";
const DEFAULT_TERMINAL_HEIGHT = 220;
const MIN_TERMINAL_HEIGHT = 112;
const MIN_EDITOR_HEIGHT = 120;

function readTerminalHeight(): number {
  const stored = Number(localStorage.getItem(TERMINAL_HEIGHT));
  return stored >= MIN_TERMINAL_HEIGHT ? stored : DEFAULT_TERMINAL_HEIGHT;
}

function storePaneSize(
  group: HTMLDivElement | null,
  separator: HTMLDivElement | null,
  layout: Layout,
  panelId: string,
  key: string,
  axis: "inline" | "block",
): void {
  const size = layout[panelId];
  if (size === undefined || !group || !separator) {
    return;
  }
  const available =
    axis === "inline"
      ? group.clientWidth - separator.offsetWidth
      : group.clientHeight - separator.offsetHeight;
  localStorage.setItem(key, String(Math.round((available * size) / 100)));
}

interface Directory {
  children: FileEntry[] | null;
  loading: boolean;
}

function changeColor(status: string): string {
  if (status.includes("D")) {
    return "text-destructive";
  }
  if (status === "??" || status.includes("A")) {
    return "text-success";
  }
  return "text-warning";
}

type ExplorerRow =
  | { entry: FileEntry; depth: number; directory: Directory | undefined }
  | { change: FileChange };

function flattenTree(
  entries: FileEntry[],
  directories: ReadonlyMap<string, Directory>,
): ExplorerRow[] {
  const rows: ExplorerRow[] = [];
  const visit = (children: FileEntry[], depth: number): void => {
    for (const entry of children) {
      const directory = directories.get(entry.path);
      rows.push({ entry, directory, depth });
      if (entry.directory && directory?.children) {
        visit(directory.children, depth + 1);
      }
    }
  };
  visit(entries, 0);
  return rows;
}

const ExplorerList = memo(function ExplorerList({
  rows,
  active,
  onOpen,
  onToggle,
  empty,
}: {
  rows: ExplorerRow[];
  active: string | null;
  onOpen: (path: string) => void;
  onToggle: (path: string) => void;
  empty: string;
}): React.JSX.Element {
  const scroll = useRef<HTMLDivElement>(null);
  const pendingFocus = useRef<number | null>(null);
  const getItemKey = useCallback(
    (index: number) => {
      const row = rows[index];
      return "entry" in row ? row.entry.path : row.change.path;
    },
    [rows],
  );
  const list = useVirtualizer({
    count: rows.length,
    getItemKey,
    getScrollElement: () => scroll.current,
    estimateSize: () => 23,
    overscan: 8,
  });
  const focusRow = (index: number): void => {
    const button = scroll.current?.querySelector<HTMLButtonElement>(
      `li[data-index="${index}"] button`,
    );
    if (button) {
      pendingFocus.current = null;
      button.focus({ preventScroll: true });
    }
  };
  useLayoutEffect(() => {
    if (pendingFocus.current !== null) {
      focusRow(pendingFocus.current);
    }
  });

  const navigate = (event: React.KeyboardEvent<HTMLUListElement>): void => {
    const row = (event.target as HTMLElement).closest<HTMLLIElement>(
      "li[data-index]",
    );
    if (!row) {
      return;
    }
    const index = Number(row.dataset.index);
    const target = {
      ArrowUp: Math.max(0, index - 1),
      ArrowDown: Math.min(rows.length - 1, index + 1),
      Home: 0,
      End: rows.length - 1,
    }[event.key];
    if (target === undefined) {
      return;
    }
    event.preventDefault();
    pendingFocus.current = target;
    list.scrollToIndex(target);
    focusRow(target);
  };

  return (
    <div ref={scroll} className="file-list">
      {rows.length ? (
        <ul
          onKeyDown={navigate}
          className="relative"
          style={{ height: list.getTotalSize() }}
        >
          {list.getVirtualItems().map(({ index, key, start }) => {
            const row = rows[index];
            const path = "entry" in row ? row.entry.path : row.change.path;
            return (
              <li
                key={key}
                data-index={index}
                className="absolute inset-x-0 top-0"
                style={{ transform: `translateY(${start}px)` }}
              >
                {"entry" in row ? (
                  <button
                    type="button"
                    className="file-row"
                    style={{ paddingInlineStart: 7 + row.depth * 12 }}
                    title={path}
                    aria-current={active === path ? "true" : undefined}
                    aria-expanded={
                      row.entry.directory ? Boolean(row.directory) : undefined
                    }
                    onClick={() => {
                      if (row.entry.directory) {
                        onToggle(path);
                      } else {
                        onOpen(path);
                      }
                    }}
                  >
                    <span className="grid size-3 shrink-0 place-items-center text-muted-foreground [&>svg]:size-3">
                      {row.directory?.loading ? (
                        <Spinner />
                      ) : row.entry.directory ? (
                        row.directory ? (
                          <ChevronDownIcon />
                        ) : (
                          <ChevronRightIcon />
                        )
                      ) : null}
                    </span>
                    <FileIcon
                      path={row.entry.name}
                      directory={row.entry.directory}
                      expanded={Boolean(row.directory)}
                    />
                    <span
                      className={
                        row.entry.gitIgnored
                          ? "truncate text-muted-foreground"
                          : "truncate"
                      }
                    >
                      {row.entry.name}
                    </span>
                  </button>
                ) : (
                  <button
                    type="button"
                    className="file-row"
                    title={path}
                    aria-current={active === path ? "true" : undefined}
                    onClick={() => {
                      onOpen(path);
                    }}
                  >
                    <FileIcon path={path} />
                    <span className="truncate">{folderName(path)}</span>
                    <span
                      className={`ml-auto shrink-0 font-mono text-[10px] font-semibold ${changeColor(row.change.status)}`}
                    >
                      {row.change.status}
                    </span>
                  </button>
                )}
              </li>
            );
          })}
        </ul>
      ) : (
        <p className="explorer-empty">{empty}</p>
      )}
    </div>
  );
});

export interface EditorPanelHandle {
  save: () => void;
}

export interface EditorPanelStatus {
  dirty: boolean;
  canSave: boolean;
  closePromptOpen: boolean;
}

export const EditorPanel = memo(function EditorPanel({
  ref,
  cwd,
  git,
  visible,
  dark,
  expanded,
  canExpand,
  onExpand,
  onClose,
  onStatusChange,
}: {
  ref: Ref<EditorPanelHandle>;
  cwd: string;
  git: boolean;
  visible: boolean;
  dark: boolean;
  expanded: boolean;
  canExpand: boolean;
  onExpand: () => void;
  onClose: () => void;
  onStatusChange: (status: EditorPanelStatus) => void;
}): React.JSX.Element {
  const { t } = useTranslation();

  const [entries, setEntries] = useState<FileEntry[]>([]);
  const [directories, setDirectories] = useState(
    () => new Map<string, Directory>(),
  );
  const directoryRequests = useRef(new Map<string, symbol>());
  const fileGroup = useRef<HTMLDivElement>(null);
  const fileDivider = useRef<HTMLDivElement>(null);
  const tabList = useRef<HTMLDivElement>(null);
  const [explorerWidth] = useState(() => {
    const stored = Number(localStorage.getItem(EXPLORER_WIDTH));
    return stored >= MIN_EXPLORER_WIDTH && stored <= MAX_EXPLORER_WIDTH
      ? stored
      : 184;
  });
  const [snapshot, setSnapshot] = useState<WorkspaceSnapshot | null>(null);
  const [tabs, setTabs] = useState<Tab[]>([]);
  const tabsRef = useRef(tabs);
  useEffect(() => {
    tabsRef.current = tabs;
  }, [tabs]);
  const [active, setActive] = useState<string | null>(null);
  const [diff, setDiff] = useState(false);
  const [follow, setFollow] = useState(true);
  const [terminalOpen, setTerminalOpen] = useState(false);
  const [terminalHeight, setTerminalHeight] = useState(readTerminalHeight);
  const editorGroup = useRef<HTMLDivElement>(null);
  const terminalDivider = useRef<HTMLDivElement>(null);
  const [view, setView] = useState<"files" | "changes">("changes");
  const [selecting, setSelecting] = useState(false);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [saving, setSaving] = useState<string | null>(null);
  const saveRequest = useRef<string | null>(null);
  const [closing, setClosing] = useState<string | null>(null);
  const request = useRef(0);
  const alive = useRef(true);
  const rootRequest = useRef(0);
  const snapshotPending = useRef(false);
  const snapshotDirty = useRef(false);
  const fileRequests = useRef(new Map<string, symbol>());

  const readDirectory = useCallback(async (path: string, opening = false) => {
    const token = Symbol(path);
    directoryRequests.current.set(path, token);
    try {
      const children = await window.electronApi.workspaceList(path);
      if (alive.current && directoryRequests.current.get(path) === token) {
        setDirectories((current) => {
          if (!current.has(path)) {
            return current;
          }
          return new Map(current).set(path, { children, loading: false });
        });
      }
    } catch (cause) {
      if (
        !alive.current ||
        directoryRequests.current.get(path) !== token ||
        !opening
      ) {
        return;
      }
      setDirectories((current) => {
        const next = new Map(current);
        next.delete(path);
        return next;
      });
      toast.error(errorText(cause));
    } finally {
      if (directoryRequests.current.get(path) === token) {
        directoryRequests.current.delete(path);
      }
    }
  }, []);

  const directoriesRef = useRef(directories);
  const toggleDirectory = useCallback(
    (path: string): void => {
      if (directoriesRef.current.has(path)) {
        directoryRequests.current.delete(path);
        setDirectories((current) => {
          const next = new Map(current);
          next.delete(path);
          return next;
        });
      } else {
        setDirectories((current) =>
          new Map(current).set(path, { children: null, loading: true }),
        );
        void readDirectory(path, true);
      }
    },
    [readDirectory],
  );
  useEffect(() => {
    directoriesRef.current = directories;
  }, [directories]);

  const refreshSnapshot = useCallback(async () => {
    snapshotDirty.current = true;
    if (snapshotPending.current) {
      return;
    }
    snapshotPending.current = true;
    try {
      while (snapshotDirty.current && alive.current) {
        snapshotDirty.current = false;
        try {
          const state = await window.electronApi.workspaceSnapshot();
          if (alive.current) {
            setSnapshot(state);
          }
        } catch (cause) {
          if (alive.current) {
            setError(errorText(cause));
          }
        }
      }
    } finally {
      snapshotPending.current = false;
    }
  }, []);

  const refresh = useCallback(
    (paths: string[] | null = null) => {
      const parents = paths
        ? new Set(
            paths.map((path) =>
              path.slice(0, Math.max(0, path.lastIndexOf("/"))),
            ),
          )
        : null;
      for (const [path, directory] of directoriesRef.current) {
        if (
          !directory.loading &&
          (!parents ||
            parents.has(path) ||
            paths?.some(
              (changed) => path === changed || path.startsWith(`${changed}/`),
            ))
        ) {
          void readDirectory(path);
        }
      }
      if (!parents || parents.has("")) {
        const token = ++rootRequest.current;
        void window.electronApi
          .workspaceList()
          .then((files) => {
            if (alive.current && token === rootRequest.current) {
              setEntries(files);
            }
          })
          .catch((cause: unknown) => {
            if (alive.current && token === rootRequest.current) {
              setError(errorText(cause));
            }
          });
      }
      void refreshSnapshot();
    },
    [readDirectory, refreshSnapshot],
  );

  const refreshTabs = useCallback(
    (paths: string[] | null) => {
      const affected = tabsRef.current.filter(
        ({ file }) =>
          !paths ||
          paths.some(
            (path) => file.path === path || file.path.startsWith(`${path}/`),
          ),
      );
      if (!affected.length) {
        return;
      }
      const requests = fileRequests.current;
      void Promise.all(
        affected.map(async ({ file }) => {
          const token = Symbol(file.path);
          requests.set(file.path, token);
          let updated: FileSnapshot | null = null;
          try {
            updated = await window.electronApi.workspaceRead(cwd, file.path);
          } catch {
            // Keep the draft available when the disk version cannot be read.
          }
          return { file, token, updated };
        }),
      ).then((results) => {
        if (!alive.current) {
          return;
        }
        const updates = new Map(
          results
            .filter(({ file, token }) => {
              if (requests.get(file.path) !== token) {
                return false;
              }
              requests.delete(file.path);
              return true;
            })
            .map((result) => [result.file.path, result]),
        );
        setTabs((current) => {
          const next = current.map((item) => {
            const update = updates.get(item.file.path);
            if (item.file.revision !== update?.file.revision) {
              return item;
            }
            if (!update.updated) {
              return item.conflict ? item : { ...item, conflict: true };
            }
            if (item.file.revision === update.updated.revision) {
              return item;
            }
            return item.value !== item.file.content
              ? item.conflict
                ? item
                : { ...item, conflict: true }
              : {
                  file: update.updated,
                  value: update.updated.content,
                  conflict: false,
                };
          });
          return next.some((item, index) => item !== current[index])
            ? next
            : current;
        });
      });
    },
    [cwd],
  );

  const openFiles = useCallback(
    async (paths: string[]) => {
      const token = ++request.current;
      const openPaths = new Set(tabsRef.current.map(({ file }) => file.path));
      const missing = paths.filter((path) => !openPaths.has(path));
      setError(null);
      setLoading(missing.length > 0);
      if (!missing.length) {
        setActive(paths[0]);
        return;
      }

      const results = await Promise.allSettled(
        missing.map((path) => window.electronApi.workspaceRead(cwd, path)),
      );
      if (!alive.current || token !== request.current) {
        return;
      }
      const opened = new Map<string, FileSnapshot>();
      const errors: string[] = [];
      for (const [index, result] of results.entries()) {
        const path = missing[index];
        if (result.status === "fulfilled") {
          opened.set(path, result.value);
        } else {
          errors.push(`${path}: ${errorText(result.reason)}`);
        }
      }
      setTabs((current) => {
        const next = new Map(current.map((tab) => [tab.file.path, tab]));
        for (const file of opened.values()) {
          if (!next.has(file.path)) {
            next.set(file.path, { file, value: file.content, conflict: false });
          }
        }
        return [...next.values()];
      });
      const activePath = paths.find(
        (path) =>
          opened.has(path) ||
          tabsRef.current.some(({ file }) => file.path === path),
      );
      if (activePath !== undefined) {
        setActive(opened.get(activePath)?.path ?? activePath);
      }
      setLoading(false);
      setError(errors.length ? errors.join("\n") : null);
    },
    [cwd],
  );

  const open = useCallback((path: string) => openFiles([path]), [openFiles]);

  const chooseFiles = async (): Promise<void> => {
    setSelecting(true);
    try {
      const paths = await window.electronApi.workspaceSelectFiles(cwd);
      if (alive.current && paths.length) {
        await openFiles(paths);
      }
    } catch (cause) {
      toast.error(errorText(cause));
    } finally {
      setSelecting(false);
    }
  };

  useEffect(() => {
    alive.current = true;
    return () => {
      alive.current = false;
      request.current++;
      rootRequest.current++;
    };
  }, []);

  useEffect(() => {
    if (!visible) {
      return;
    }
    if (git) {
      refresh();
    }
    refreshTabs(null);
    return subscribeBridgeEvents((event) => {
      if (event.type === "workspace_changed" && event.data.cwd === cwd) {
        if (git) {
          refresh(event.data.paths?.length ? event.data.paths : null);
        }
        refreshTabs(event.data.paths);
      }
    });
  }, [cwd, git, refresh, refreshTabs, visible]);

  const dirty = tabs.some((tab) => tab.value !== tab.file.content);
  useEffect(() => {
    if (!visible || !git || !follow || dirty) {
      return;
    }
    const off = subscribeBridgeEvents((event) => {
      if (event.type === "tool_use" && event.data.workspacePath) {
        void open(event.data.workspacePath);
      }
      if (
        event.type === "workspace_changed" &&
        event.data.cwd === cwd &&
        tabsRef.current.length === 0
      ) {
        const path = event.data.paths?.at(-1);
        if (path) {
          void open(path);
        }
      }
    });
    return off;
  }, [visible, git, follow, dirty, cwd, open]);

  const tab = tabs.find((item) => item.file.path === active);
  const canSave = Boolean(
    tab &&
    !saving &&
    tab.value !== tab.file.content &&
    !tab.conflict &&
    !tab.file.deleted,
  );
  const closePromptOpen = closing !== null;
  useLayoutEffect(() => {
    onStatusChange({ dirty, canSave, closePromptOpen });
  }, [dirty, canSave, closePromptOpen, onStatusChange]);
  useEffect(() => {
    tabList.current?.querySelector('[aria-selected="true"]')?.scrollIntoView({
      block: "nearest",
      inline: "nearest",
    });
  }, [active]);
  const save = useCallback(async () => {
    const current = tabsRef.current.find((item) => item.file.path === active);
    if (
      !current ||
      current.value === current.file.content ||
      current.conflict ||
      current.file.deleted ||
      saveRequest.current
    ) {
      return;
    }
    saveRequest.current = current.file.path;
    setSaving(current.file.path);
    try {
      const file = await window.electronApi.workspaceSave(
        cwd,
        current.file.path,
        current.value,
        current.file.revision,
      );
      setTabs((items) =>
        items.map((item) =>
          item.file.path === file.path
            ? { ...item, file, conflict: false }
            : item,
        ),
      );
      toast.success(i18n.t("editor.saved"));
    } catch (cause) {
      toast.error(errorText(cause));
      refreshTabs([current.file.path]);
    } finally {
      saveRequest.current = null;
      setSaving(null);
    }
  }, [active, cwd, refreshTabs]);

  const saveActive = useCallback(() => {
    void save();
  }, [save]);
  useImperativeHandle(ref, () => ({ save: saveActive }), [saveActive]);

  const closeTab = (path: string): void => {
    if (saveRequest.current === path) {
      return;
    }
    setTabs((current) => current.filter((item) => item.file.path !== path));
    if (active === path) {
      const index = tabs.findIndex((item) => item.file.path === path);
      setActive((tabs[index + 1] ?? tabs[index - 1])?.file.path ?? null);
    }
    setClosing(null);
  };

  const openFromExplorer = useCallback(
    (path: string): void => {
      setFollow(false);
      void open(path);
    },
    [open],
  );

  const rows = useMemo(
    () =>
      view === "files"
        ? flattenTree(entries, directories)
        : (snapshot?.changes ?? []).map((change) => ({ change })),
    [view, entries, directories, snapshot],
  );
  const updateValue = useCallback((path: string, value: string) => {
    setTabs((items) =>
      items.map((item) =>
        item.file.path === path ? { ...item, value } : item,
      ),
    );
  }, []);
  const crumbs = tab?.file.path.split("/") ?? [];
  const name = folderName(cwd);
  const expandLabel = expanded ? t("editor.restore") : t("editor.expand");

  return (
    <section
      className="editor-workspace flex h-full min-w-0 flex-col"
      aria-label={t("editor.files")}
    >
      <FileIconDefinitions />
      <div className="editor-heading">
        <FilesIcon className="size-4 shrink-0 text-accent-foreground" />
        <h2 className="text-[13px] font-semibold">{t("editor.files")}</h2>
        <div className="ml-auto flex items-center gap-0.5">
          {!git ? (
            <Button
              variant="ghost"
              size="sm"
              disabled={selecting}
              onClick={() => {
                void chooseFiles();
              }}
            >
              <FolderOpenIcon /> {t("editor.openFiles")}
            </Button>
          ) : null}
          <Button
            variant={terminalOpen ? "secondary" : "ghost"}
            size="icon-sm"
            title={
              terminalOpen
                ? t("editor.closeTerminal")
                : t("editor.openTerminal")
            }
            aria-label={t("editor.terminal")}
            aria-pressed={terminalOpen}
            onClick={() => {
              if (!terminalOpen) {
                setTerminalHeight(readTerminalHeight());
              }
              setTerminalOpen(!terminalOpen);
            }}
          >
            <TerminalIcon />
          </Button>
          <Button
            variant="ghost"
            size="icon-sm"
            title={t("editor.refresh")}
            aria-label={t("editor.refresh")}
            onClick={() => {
              if (git) {
                refresh();
              }
              refreshTabs(null);
            }}
          >
            <RefreshCwIcon />
          </Button>
          {canExpand ? (
            <Button
              variant="ghost"
              size="icon-sm"
              title={expandLabel}
              aria-label={expandLabel}
              onClick={onExpand}
            >
              {expanded ? <Minimize2Icon /> : <Maximize2Icon />}
            </Button>
          ) : null}
          <Button
            variant="ghost"
            size="icon-sm"
            title={t("editor.closeKeepDrafts")}
            aria-label={t("editor.close")}
            onClick={onClose}
          >
            <XIcon />
          </Button>
        </div>
      </div>
      <Group
        className="min-h-0 flex-1"
        orientation="horizontal"
        elementRef={fileGroup}
        onLayoutChanged={(layout, meta) => {
          if (meta.isUserInteraction) {
            storePaneSize(
              fileGroup.current,
              fileDivider.current,
              layout,
              "file-explorer",
              EXPLORER_WIDTH,
              "inline",
            );
          }
        }}
      >
        {git ? (
          <>
            <Panel
              id="file-explorer"
              className="min-w-0"
              defaultSize={explorerWidth}
              minSize={MIN_EXPLORER_WIDTH}
              maxSize={MAX_EXPLORER_WIDTH}
              groupResizeBehavior="preserve-pixel-size"
            >
              <nav
                className="file-explorer @container/explorer"
                aria-label={t("editor.projectFiles")}
              >
                <div className="explorer-project" title={cwd}>
                  <FileIcon path={name} root />
                  <span className="truncate">{name}</span>
                </div>
                <div
                  className="explorer-views"
                  aria-label={t("editor.views")}
                  role="group"
                >
                  <button
                    type="button"
                    aria-pressed={view === "changes"}
                    onClick={() => {
                      setView("changes");
                    }}
                  >
                    {t("editor.changes")}
                    {snapshot?.changes.length ? (
                      <span className="tabular-nums">
                        {snapshot.changes.length}
                      </span>
                    ) : null}
                  </button>
                  <button
                    type="button"
                    aria-pressed={view === "files"}
                    onClick={() => {
                      setView("files");
                    }}
                  >
                    {t("editor.files")}
                  </button>
                </div>
                <ExplorerList
                  key={view}
                  rows={rows}
                  active={active}
                  onOpen={openFromExplorer}
                  onToggle={toggleDirectory}
                  empty={
                    view === "files"
                      ? t("editor.noFiles")
                      : t("editor.noChanges")
                  }
                />
                <div className="explorer-footer">
                  {snapshot?.branch ? (
                    <span
                      className="flex min-w-0 items-center gap-1.5"
                      title={snapshot.branch}
                    >
                      <GitBranchIcon className="size-3 shrink-0" />
                      <span className="truncate">{snapshot.branch}</span>
                    </span>
                  ) : null}
                  <button
                    type="button"
                    className="explorer-follow"
                    onClick={() => {
                      setFollow((current) => !current);
                    }}
                    aria-pressed={follow}
                    title={t("editor.followChanges")}
                    aria-label={t("editor.followChanges")}
                  >
                    <RadioIcon className="size-3.5 shrink-0" />
                    <span className="hidden @min-[155px]/explorer:inline">
                      {follow ? t("editor.following") : t("editor.follow")}
                    </span>
                  </button>
                </div>
              </nav>
            </Panel>
            <Separator
              elementRef={fileDivider}
              aria-label={t("editor.resizeExplorer")}
              className="workspace-divider"
            />
          </>
        ) : null}
        <Panel
          id="file-editor"
          minSize={178}
          className="@container/editor flex min-w-0 flex-col overflow-hidden"
        >
          {tabs.length ? (
            <div
              ref={tabList}
              className="editor-tabs"
              role="tablist"
              aria-label={t("editor.openFiles")}
            >
              {tabs.map((item) => (
                <div
                  className="editor-tab"
                  data-active={active === item.file.path}
                  key={item.file.path}
                >
                  <button
                    type="button"
                    className="editor-tab-label"
                    role="tab"
                    aria-selected={active === item.file.path}
                    onClick={() => {
                      void open(item.file.path);
                    }}
                    title={item.file.path}
                  >
                    <FileIcon path={item.file.path} />
                    <span className="truncate">
                      {folderName(item.file.path)}
                    </span>
                    {item.value !== item.file.content ? (
                      <span
                        className="size-1.5 shrink-0 rounded-full bg-primary"
                        role="img"
                        aria-label={t("editor.unsaved")}
                      />
                    ) : null}
                  </button>
                  <button
                    type="button"
                    className="editor-tab-close"
                    aria-label={t("editor.closeFile", { path: item.file.path })}
                    title={t("editor.closeFile", { path: item.file.path })}
                    disabled={saving === item.file.path}
                    onClick={() => {
                      if (item.value !== item.file.content) {
                        setClosing(item.file.path);
                      } else {
                        closeTab(item.file.path);
                      }
                    }}
                  >
                    <XIcon className="size-3" />
                  </button>
                </div>
              ))}
            </div>
          ) : null}
          {tab ? (
            <div className="editor-actions">
              <ol
                className="editor-path"
                aria-label={t("editor.path")}
                title={tab.file.path}
              >
                {crumbs.map((part, index) => (
                  <li
                    key={index}
                    className="flex min-w-0 items-center gap-1 last:text-foreground"
                  >
                    {index > 0 ? (
                      <ChevronRightIcon className="size-3 shrink-0" />
                    ) : null}
                    <span className="truncate">{part}</span>
                  </li>
                ))}
              </ol>
              {git ? (
                <Button
                  variant={diff ? "secondary" : "ghost"}
                  size="sm"
                  onClick={() => {
                    setDiff((value) => !value);
                  }}
                  aria-pressed={diff}
                  aria-label={t("editor.compareChanges")}
                  title={t("editor.compareChanges")}
                >
                  <FileDiffIcon />
                  <span className="@max-[340px]/editor:hidden">
                    {t("editor.compare")}
                  </span>
                </Button>
              ) : null}
              <Button
                variant="ghost"
                size="sm"
                aria-label={t("editor.save")}
                aria-keyshortcuts={shortcutKeys("saveFile")}
                title={`${t("editor.save")} · ${shortcutLabel("saveFile")}`}
                disabled={!canSave}
                onClick={saveActive}
              >
                <SaveIcon />
                <span className="@max-[340px]/editor:hidden">
                  {saving === tab.file.path
                    ? t("editor.saving")
                    : t("editor.save")}
                </span>
              </Button>
            </div>
          ) : null}
          {tab?.conflict ? (
            <div
              role="alert"
              className="bg-[color-mix(in_srgb,var(--warning)_9%,var(--card))] px-3 py-2.5 text-[11px] leading-[1.8] text-warning [&_button]:ml-2 [&_button]:underline"
            >
              {t("editor.changed")}
              {git ? (
                <button
                  onClick={() => {
                    void window.electronApi
                      .workspaceRead(cwd, tab.file.path)
                      .then((file) => {
                        setTabs((items) =>
                          items.map((item) =>
                            item.file.path === file.path
                              ? {
                                  ...item,
                                  file: { ...file, baseline: file.content },
                                  conflict: false,
                                }
                              : item,
                          ),
                        );
                        setDiff(true);
                      })
                      .catch((cause: unknown) => toast.error(errorText(cause)));
                  }}
                >
                  {t("editor.compareDisk")}
                </button>
              ) : null}
              <button
                onClick={() => {
                  void window.electronApi
                    .workspaceRead(cwd, tab.file.path)
                    .then((file) => {
                      setTabs((items) =>
                        items.map((item) =>
                          item.file.path === file.path
                            ? { file, value: file.content, conflict: false }
                            : item,
                        ),
                      );
                    })
                    .catch((cause: unknown) => toast.error(errorText(cause)));
                }}
              >
                {t("editor.discard")}
              </button>
            </div>
          ) : null}
          {error ? (
            <div
              role="alert"
              className="max-h-28 overflow-auto px-4 py-3 text-xs wrap-anywhere whitespace-pre-line text-destructive"
            >
              {error}
            </div>
          ) : null}
          <Group
            className="min-h-0 flex-1"
            orientation="vertical"
            elementRef={editorGroup}
            onLayoutChanged={(layout, meta) => {
              if (meta.isUserInteraction) {
                storePaneSize(
                  editorGroup.current,
                  terminalDivider.current,
                  layout,
                  "integrated-terminal",
                  TERMINAL_HEIGHT,
                  "block",
                );
              }
            }}
          >
            <Panel
              id="editor-content"
              className="relative min-h-0 overflow-hidden"
              minSize={MIN_EDITOR_HEIGHT}
            >
              {tab ? (
                <Suspense
                  fallback={
                    <div className="editor-empty text-xs" role="status">
                      <Spinner aria-hidden="true" />
                      {t("editor.loading")}
                    </div>
                  }
                >
                  <MonacoSurface
                    path={tab.file.path}
                    openPaths={tabs.map((item) => item.file.path)}
                    deleted={tab.file.deleted}
                    value={tab.value}
                    baseline={
                      git && diff
                        ? tab.conflict
                          ? tab.file.content
                          : tab.file.baseline
                        : undefined
                    }
                    dark={dark}
                    onChange={updateValue}
                    onSave={saveActive}
                  />
                </Suspense>
              ) : (
                <div className="editor-empty">
                  <span className="editor-empty-icon" aria-hidden="true">
                    <FileCode2Icon className="size-6" />
                  </span>
                  <p className="text-sm font-medium text-foreground">
                    {t("editor.empty")}
                  </p>
                  {git ? (
                    <Button
                      size="sm"
                      variant="ghost"
                      className="text-accent-foreground"
                      onClick={() => {
                        setView("files");
                      }}
                    >
                      <PanelLeftIcon /> {t("editor.browse")}
                    </Button>
                  ) : null}
                </div>
              )}
              {loading ? (
                <div
                  className="absolute top-3 right-3 z-10 flex items-center gap-1.5 rounded-md border bg-card px-2 py-1 text-xs text-muted-foreground"
                  role="status"
                >
                  <Spinner aria-hidden="true" /> {t("editor.opening")}
                </div>
              ) : null}
            </Panel>
            {terminalOpen ? (
              <>
                <Separator
                  elementRef={terminalDivider}
                  aria-label={t("editor.resizeTerminal")}
                  className="workspace-divider terminal-divider"
                />
                <Panel
                  id="integrated-terminal"
                  className="flex min-h-0 flex-col overflow-hidden"
                  defaultSize={terminalHeight}
                  minSize={MIN_TERMINAL_HEIGHT}
                  groupResizeBehavior="preserve-pixel-size"
                >
                  <Suspense fallback={<Spinner className="m-2.5" />}>
                    <TerminalPanel cwd={cwd} dark={dark} />
                  </Suspense>
                </Panel>
              </>
            ) : null}
          </Group>
        </Panel>
      </Group>
      <Dialog
        open={closePromptOpen}
        onOpenChange={(value) => {
          if (!value) {
            setClosing(null);
          }
        }}
      >
        <DialogContent>
          <DialogTitle>{t("editor.closeUnsaved")}</DialogTitle>
          <DialogDescription>{t("editor.discardNotice")}</DialogDescription>
          <div className="flex flex-wrap justify-end gap-2">
            <Button
              variant="outline"
              onClick={() => {
                setClosing(null);
              }}
            >
              {t("editor.keep")}
            </Button>
            <Button
              variant="destructive"
              onClick={() => {
                if (closing) {
                  closeTab(closing);
                }
              }}
            >
              {t("editor.discardClose")}
            </Button>
          </div>
        </DialogContent>
      </Dialog>
    </section>
  );
});
