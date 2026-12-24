import { AgentPreferences } from "@renderer/components/chat/agent-preferences";
import { ProviderForm } from "@renderer/components/chat/provider-form";
import { Button } from "@renderer/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
} from "@renderer/components/ui/dialog";
import { Input } from "@renderer/components/ui/input";
import { ChoiceSelect } from "@renderer/components/ui/select";
import { Separator } from "@renderer/components/ui/separator";
import { Spinner } from "@renderer/components/ui/spinner";
import {
  ToggleGroup,
  ToggleGroupItem,
} from "@renderer/components/ui/toggle-group";
import { statusLabel } from "@shared/i18n";
import type { ModelListResult, SettingsSnapshot } from "@shared/ipc-types";
import { cn } from "cn";
import {
  CheckIcon,
  PlusIcon,
  RefreshCwIcon,
  SunIcon,
  MoonIcon,
  MonitorIcon,
  Settings2Icon,
  FileCogIcon,
  ScrollTextIcon,
} from "lucide-react";
import { useCallback, useEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

function Section({
  title,
  action,
  children,
}: {
  title: string;
  action?: React.ReactNode;
  children: React.ReactNode;
}): React.JSX.Element {
  return (
    <section className="flex min-w-0 flex-col gap-3">
      <div className="flex items-center justify-between gap-3">
        <h3 className="text-sm font-semibold">{title}</h3>
        {action}
      </div>
      {children}
    </section>
  );
}

export function SettingsDialog({
  open,
  onOpenChange,
  streaming,
  themeMode,
  onThemeMode,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  streaming: boolean;
  themeMode: "system" | "light" | "dark";
  onThemeMode: (mode: "system" | "light" | "dark") => void;
}): React.JSX.Element | null {
  const { t } = useTranslation();

  const modelRequest = useRef(0);
  const [settings, setSettings] = useState<SettingsSnapshot | null>(null);
  const [models, setModels] = useState<ModelListResult | null>(null);
  const [modelDraft, setModelDraft] = useState("");
  const [busy, setBusy] = useState(false);
  const [addingProvider, setAddingProvider] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    if (!open) {
      return;
    }
    let cancelled = false;
    modelRequest.current++;
    // Reset happens inside the async continuation so the effect body stays
    // free of synchronous setState (avoids cascading renders).
    void window.electronApi
      .getSettings()
      .then((snapshot) => {
        if (cancelled) {
          return;
        }
        setModels(null);
        setError("");
        setSettings(snapshot);
        setModelDraft(snapshot.model);
      })
      .catch((cause: unknown) => {
        if (!cancelled) {
          setError(cause instanceof Error ? cause.message : String(cause));
        }
      });
    return () => {
      cancelled = true;
    };
  }, [open]);

  const applyProvider = useCallback((index: number) => {
    modelRequest.current++;
    setModels(null);
    setBusy(true);
    void window.electronApi
      .setProvider(index)
      .then(() => window.electronApi.getSettings())
      .then((snapshot) => {
        setSettings(snapshot);
        setModelDraft(snapshot.model);
        setModels(null);
      })
      .catch((error: unknown) => toast.error(String(error)))
      .finally(() => {
        setBusy(false);
      });
  }, []);

  const applyModel = useCallback((model: string) => {
    const trimmed = model.trim();
    if (!trimmed) {
      return;
    }
    setBusy(true);
    void window.electronApi
      .setModel(trimmed)
      .then(() => window.electronApi.getSettings())
      .then((snapshot) => {
        setSettings(snapshot);
        setModelDraft(snapshot.model);
      })
      .catch((error: unknown) => toast.error(String(error)))
      .finally(() => {
        setBusy(false);
      });
  }, []);

  const applyThinking = useCallback((level: string) => {
    if (!level) {
      return;
    }
    setBusy(true);
    void window.electronApi
      .setThinkingLevel(level)
      .then(() => window.electronApi.getSettings())
      .then(setSettings)
      .catch((error: unknown) => toast.error(String(error)))
      .finally(() => {
        setBusy(false);
      });
  }, []);

  const discoverModels = useCallback(() => {
    const request = ++modelRequest.current;
    setModels({ status: "loading", models: [], current: modelDraft });
    void window.electronApi
      .listModels()
      .then((result) => {
        if (modelRequest.current === request) {
          setModels(result);
        }
      })
      .catch((cause: unknown) => {
        if (modelRequest.current !== request) {
          return;
        }
        setModels({ status: "error", models: [], current: modelDraft });
        toast.error(String(cause));
      });
  }, [modelDraft]);

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="flex max-h-[min(800px,calc(100dvh-48px))] flex-col gap-0 overflow-hidden p-0 sm:max-w-xl">
        <DialogHeader className="flex-row items-center gap-3 border-b border-border/70 px-4 py-3 sm:px-6">
          <span
            className="grid size-8 shrink-0 place-items-center rounded-lg bg-accent text-accent-foreground"
            aria-hidden="true"
          >
            <Settings2Icon className="size-4" />
          </span>
          <DialogTitle>{t("common.settings")}</DialogTitle>
          <DialogDescription className="sr-only">
            {t("settings.description")}
          </DialogDescription>
        </DialogHeader>

        <div className="min-h-0 min-w-0 flex-1 space-y-5 overflow-y-auto overscroll-contain px-4 py-5 sm:px-6">
          <Section title={t("settings.appearance")}>
            <div className="flex min-w-0 flex-wrap items-center gap-3 rounded-xl border border-border/75 bg-surface p-3">
              <span
                className="grid size-8 shrink-0 place-items-center rounded-lg bg-accent text-accent-foreground"
                aria-hidden="true"
              >
                {themeMode === "system" ? (
                  <MonitorIcon className="size-4" />
                ) : themeMode === "dark" ? (
                  <MoonIcon className="size-4" />
                ) : (
                  <SunIcon className="size-4" />
                )}
              </span>
              <div className="min-w-24 flex-1">
                <p className="text-[13px] font-medium">{t("settings.theme")}</p>
                <p className="text-xs text-muted-foreground">
                  {t("settings.themeName")}
                </p>
              </div>
              <ChoiceSelect
                label={t("settings.theme")}
                disabled={streaming || busy}
                value={themeMode}
                onValueChange={onThemeMode}
                options={[
                  { value: "system", label: t("settings.system") },
                  { value: "light", label: t("settings.light") },
                  { value: "dark", label: t("settings.dark") },
                ]}
                className="min-w-28 bg-card"
              />
            </div>
          </Section>
          {error ? (
            <p role="alert" className="py-6 text-sm text-destructive">
              {error}
            </p>
          ) : !settings ? (
            <div className="flex items-center gap-2 py-8 text-sm text-muted-foreground">
              <Spinner /> {t("common.loading")}
            </div>
          ) : (
            <fieldset
              disabled={streaming}
              className="flex min-w-0 flex-col gap-5 disabled:opacity-60"
            >
              {streaming ? (
                <p className="text-xs text-muted-foreground">
                  {t("settings.locked")}
                </p>
              ) : null}
              <Section
                title={t("settings.providers")}
                action={
                  !addingProvider && settings.providers.length > 0 ? (
                    <Button
                      variant="ghost"
                      size="xs"
                      onClick={() => {
                        setAddingProvider(true);
                      }}
                    >
                      <PlusIcon /> {t("common.addProvider")}
                    </Button>
                  ) : null
                }
              >
                {addingProvider || settings.providers.length === 0 ? (
                  <ProviderForm
                    onCancel={() => {
                      setAddingProvider(false);
                    }}
                    onSaved={() => {
                      setAddingProvider(false);
                      void window.electronApi
                        .getSettings()
                        .then(setSettings)
                        .catch((error: unknown) => toast.error(String(error)));
                    }}
                  />
                ) : null}
                <div className="flex flex-col gap-1.5">
                  {settings.providers.map((provider, index) => {
                    const active = index === settings.currentProvider;
                    return (
                      <button
                        key={`${provider.baseUrl}-${provider.name}`}
                        type="button"
                        disabled={busy || streaming || active}
                        onClick={() => {
                          applyProvider(index);
                        }}
                        className={cn(
                          "flex min-w-0 items-center gap-3 rounded-xl border border-border px-3.5 py-3 text-left text-sm transition-colors",
                          active
                            ? "border-ring/30 bg-accent/60 disabled:opacity-100"
                            : "bg-surface hover:bg-accent/50 disabled:opacity-60",
                        )}
                      >
                        <span className="flex min-w-0 flex-1 flex-col gap-1">
                          <span
                            className="truncate font-medium"
                            title={provider.name}
                          >
                            {provider.name}
                          </span>
                          <span
                            className="truncate text-[11px] text-muted-foreground"
                            title={`${provider.protocol} · ${provider.model}`}
                          >
                            {provider.protocol} · {provider.model}
                          </span>
                        </span>
                        {active ? (
                          <CheckIcon className="ml-auto size-4 shrink-0 text-accent-foreground" />
                        ) : null}
                      </button>
                    );
                  })}
                </div>
              </Section>

              {settings.providers.length > 0 && !addingProvider ? (
                <>
                  <Separator />

                  <Section title={t("common.model")}>
                    <div className="flex gap-2">
                      <Input
                        aria-label={t("settings.modelId")}
                        value={modelDraft}
                        disabled={busy}
                        onChange={(event) => {
                          setModelDraft(event.target.value);
                        }}
                        onKeyDown={(event) => {
                          if (event.key === "Enter") {
                            applyModel(modelDraft);
                          }
                        }}
                        placeholder={settings.model}
                        className="flex-1 font-mono text-xs"
                      />
                      <Button
                        variant="secondary"
                        disabled={
                          busy ||
                          !modelDraft.trim() ||
                          modelDraft.trim() === settings.model
                        }
                        onClick={() => {
                          applyModel(modelDraft);
                        }}
                      >
                        {t("settings.apply")}
                      </Button>
                    </div>
                    <div className="flex items-center gap-2">
                      <Button
                        size="sm"
                        variant="ghost"
                        onClick={discoverModels}
                        disabled={
                          busy || streaming || models?.status === "loading"
                        }
                        className="gap-1.5 text-xs text-muted-foreground"
                      >
                        {models?.status === "loading" ? (
                          <Spinner />
                        ) : (
                          <RefreshCwIcon className="size-3" />
                        )}
                        {t("settings.loadModels")}
                      </Button>
                    </div>
                    {models && models.status !== "loading" ? (
                      models.status === "ready" ? (
                        <div className="max-h-44 overflow-y-auto rounded-lg border border-border">
                          {models.models.map((model) => {
                            const active = model.id === settings.model;
                            return (
                              <button
                                key={model.id}
                                type="button"
                                disabled={busy || streaming || active}
                                onClick={() => {
                                  applyModel(model.id);
                                }}
                                className={cn(
                                  "flex w-full min-w-0 items-center gap-2 px-3 py-2 text-left text-xs",
                                  active
                                    ? "bg-accent disabled:opacity-100"
                                    : "hover:bg-accent/50",
                                )}
                              >
                                <span
                                  className="min-w-0 flex-1 truncate font-mono"
                                  title={model.id}
                                >
                                  {model.id}
                                </span>
                                {model.name && model.name !== model.id ? (
                                  <span
                                    className="max-w-[40%] truncate text-[11px] text-muted-foreground"
                                    title={model.name}
                                  >
                                    {model.name}
                                  </span>
                                ) : null}
                                {active ? (
                                  <CheckIcon className="ml-auto size-3.5 shrink-0" />
                                ) : null}
                              </button>
                            );
                          })}
                        </div>
                      ) : (
                        <p className="text-xs text-muted-foreground">
                          {models.status === "empty"
                            ? t("settings.noModels")
                            : t("settings.loadFailed")}
                        </p>
                      )
                    ) : null}
                  </Section>

                  <Separator />

                  <Section title={t("settings.thinking")}>
                    <ToggleGroup
                      variant="outline"
                      size="sm"
                      multiple={false}
                      value={[settings.thinkingLevel]}
                      onValueChange={(values) => {
                        // Single-select: clicking the pressed item clears the array.
                        const level = values[values.length - 1];
                        if (level) {
                          applyThinking(level);
                        }
                      }}
                      className="w-full flex-wrap"
                    >
                      {settings.thinkingLevels.map((level) => (
                        <ToggleGroupItem
                          key={level}
                          value={level}
                          disabled={busy}
                        >
                          {statusLabel(t, level)}
                        </ToggleGroupItem>
                      ))}
                    </ToggleGroup>
                  </Section>
                </>
              ) : null}
            </fieldset>
          )}
          {settings ? (
            <AgentPreferences
              settings={settings}
              disabled={streaming || busy}
              onChange={setSettings}
            />
          ) : null}
        </div>
        <div className="flex shrink-0 items-center justify-between gap-2 border-t border-border/70 bg-surface px-4 py-3 sm:px-6">
          <Button
            variant="outline"
            size="sm"
            onClick={() => {
              void window.electronApi.openConfig().catch((error: unknown) => {
                toast.error(String(error));
              });
            }}
          >
            <FileCogIcon /> {t("settings.config")}
          </Button>
          <Button
            variant="ghost"
            size="sm"
            onClick={() => {
              void window.electronApi.openLogs().catch((error: unknown) => {
                toast.error(String(error));
              });
            }}
          >
            <ScrollTextIcon /> {t("settings.logs")}
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}
