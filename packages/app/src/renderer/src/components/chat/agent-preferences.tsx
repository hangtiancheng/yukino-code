import { Button } from "@renderer/components/ui/button";
import { Input } from "@renderer/components/ui/input";
import { ChoiceSelect } from "@renderer/components/ui/select";
import { Switch } from "@renderer/components/ui/switch";
import { statusLabel } from "@shared/i18n";
import type { SettingsSnapshot } from "@shared/ipc-types";
import type { PreferencesPatch } from "@yukino.js/yukino/config";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

export function AgentPreferences({
  settings,
  disabled,
  onChange,
}: {
  settings: SettingsSnapshot;
  disabled: boolean;
  onChange: (value: SettingsSnapshot) => void;
}): React.JSX.Element {
  const { t } = useTranslation();

  const [persist, setPersist] = useState(false);
  const [busy, setBusy] = useState(false);
  const [budget, setBudget] = useState(
    String(settings.preferences.values.code_mode.inline_budget),
  );
  const values = settings.preferences.values;
  const apply = (patch: PreferencesPatch): void => {
    setBusy(true);
    void window.electronApi
      .setPreferences(patch, persist)
      .then(onChange)
      .catch((error: unknown) => toast.error(String(error)))
      .finally(() => {
        setBusy(false);
      });
  };
  const locked = disabled || busy;
  return (
    <section className="space-y-4 rounded-xl border border-border/75 bg-surface p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 className="text-sm font-semibold">{t("preferences.title")}</h3>
        <ChoiceSelect
          label={t("preferences.saveTo")}
          value={persist ? "global" : "session"}
          disabled={locked}
          onValueChange={(value) => {
            setPersist(value === "global");
          }}
          options={[
            { value: "session", label: t("preferences.session") },
            { value: "global", label: t("preferences.global") },
          ]}
        />
      </div>
      <p className="text-xs text-muted-foreground">{t("preferences.notice")}</p>
      <ChoiceSelect
        label={t("preferences.tools")}
        value={values.code_mode.mode}
        disabled={locked}
        onValueChange={(mode: "off" | "on" | "only") => {
          apply({ code_mode: { mode } });
        }}
        options={[
          { value: "off", label: t("common.directTools") },
          { value: "on", label: t("preferences.both") },
          { value: "only", label: t("preferences.codeOnly") },
        ]}
      />
      <label className="block space-y-2 text-xs">
        <span>{t("preferences.budgetLabel")}</span>
        <div className="flex gap-2">
          <Input
            aria-label={t("preferences.budget")}
            type="number"
            min={0}
            max={2097152}
            step={1000}
            value={budget}
            disabled={locked}
            onChange={(event) => {
              setBudget(event.target.value);
            }}
          />
          <Button
            size="sm"
            variant="outline"
            disabled={
              locked ||
              !budget ||
              !Number.isInteger(Number(budget)) ||
              Number(budget) < 0 ||
              Number(budget) > 2097152
            }
            onClick={() => {
              apply({ code_mode: { inline_budget: Number(budget) } });
            }}
          >
            {t("preferences.apply")}
          </Button>
        </div>
      </label>
      {(
        [
          ["auto_compaction", t("preferences.autoCompact")],
          ["auto_retry", t("common.autoRetry")],
        ] as const
      ).map(([field, label]) => (
        <label
          key={field}
          className="flex items-center justify-between gap-3 text-xs"
        >
          {label}
          <Switch
            aria-label={label}
            checked={values[field]}
            disabled={locked}
            onCheckedChange={(value) => {
              apply({ [field]: value });
            }}
          />
        </label>
      ))}
      {(
        [
          ["steering_mode", t("preferences.steering")],
          ["follow_up_mode", t("preferences.followUp")],
        ] as const
      ).map(([field, label]) => (
        <ChoiceSelect
          key={field}
          label={label}
          value={values[field]}
          disabled={locked}
          onValueChange={(value: "all" | "one-at-a-time") => {
            apply({ [field]: value });
          }}
          options={[
            { value: "all", label: t("preferences.all", { label }) },
            { value: "one-at-a-time", label: t("preferences.one", { label }) },
          ]}
        />
      ))}
      <div className="space-y-3 border-t border-border/70 pt-4">
        <h4 className="text-[13px] font-semibold">
          {t("preferences.display")}
        </h4>
        {(
          [
            ["show_thinking", t("preferences.thinking")],
            ["expanded_tools", t("preferences.expand")],
          ] as const
        ).map(([field, label]) => (
          <label
            key={field}
            className="flex items-center justify-between gap-3 text-xs"
          >
            {label}
            <Switch
              aria-label={label}
              checked={values.display[field]}
              disabled={locked}
              onCheckedChange={(value) => {
                apply({ display: { [field]: value } });
              }}
            />
          </label>
        ))}
        {(
          [
            ["editor_padding", t("preferences.padding"), 0, 3],
            ["output_padding", t("preferences.spacing"), 0, 3],
            ["autocomplete_max_visible", t("preferences.suggestions"), 3, 20],
          ] as const
        ).map(([field, label, min, max]) => (
          <ChoiceSelect
            key={field}
            label={label}
            disabled={locked}
            value={String(values.display[field])}
            onValueChange={(value) => {
              apply({ display: { [field]: Number(value) } });
            }}
            options={Array.from({ length: max - min + 1 }, (_, index) => ({
              value: String(index + min),
              label: t("preferences.value", { label, value: index + min }),
            }))}
          />
        ))}
      </div>
      <details className="text-xs text-muted-foreground">
        <summary className="cursor-pointer">{t("preferences.sources")}</summary>
        <div className="mt-2 space-y-1.5">
          {settings.preferences.sources.map((source) => (
            <p key={source.field} className="break-all">
              {source.field}: {statusLabel(t, source.scope)}
              {source.path ? ` · ${source.path}` : ""}
            </p>
          ))}
        </div>
      </details>
      <Button
        size="sm"
        variant="outline"
        disabled={locked}
        onClick={() => {
          setBusy(true);
          void window.electronApi
            .reloadResources()
            .then(() => window.electronApi.getSettings())
            .then(onChange)
            .catch((error: unknown) => toast.error(String(error)))
            .finally(() => {
              setBusy(false);
            });
        }}
      >
        {t("preferences.reload")}
      </Button>
    </section>
  );
}
