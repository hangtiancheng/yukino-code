import { Button } from "@renderer/components/ui/button";
import { Input } from "@renderer/components/ui/input";
import { Label } from "@renderer/components/ui/label";
import { ChoiceSelect } from "@renderer/components/ui/select";
import type { ProviderInput } from "@shared/ipc-types";
import { useId, useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

export function ProviderForm({
  onSaved,
  onCancel,
}: {
  onSaved: () => void;
  onCancel: () => void;
}): React.JSX.Element {
  const { t } = useTranslation();

  const id = useId();
  const [input, setInput] = useState<ProviderInput>({
    name: "",
    protocol: "openai",
    base_url: "",
    api_key: "",
    model: "",
  });
  const [busy, setBusy] = useState(false);
  return (
    <form
      className="min-w-0 space-y-3 rounded-xl border bg-background p-4"
      onSubmit={(event) => {
        event.preventDefault();
        setBusy(true);
        void window.electronApi
          .saveProvider(input)
          .then(() => {
            onSaved();
          })
          .catch((error: unknown) => toast.error(String(error)))
          .finally(() => {
            setBusy(false);
          });
      }}
    >
      {(
        [
          { key: "name", label: t("common.name"), type: "text" },
          { key: "base_url", label: t("provider.url"), type: "url" },
          { key: "api_key", label: t("provider.key"), type: "password" },
          { key: "model", label: t("common.model"), type: "text" },
        ] as const
      ).map((field) => (
        <div className="space-y-1.5" key={field.key}>
          <Label htmlFor={`${id}-${field.key}`}>{field.label}</Label>
          <Input
            id={`${id}-${field.key}`}
            type={field.type}
            autoComplete="off"
            spellCheck={false}
            required
            disabled={busy}
            value={input[field.key]}
            onChange={(event) => {
              setInput((current) => ({
                ...current,
                [field.key]: event.target.value,
              }));
            }}
          />
        </div>
      ))}
      <div className="space-y-1.5">
        <Label htmlFor={`${id}-protocol`}>{t("provider.protocol")}</Label>
        <ChoiceSelect
          id={`${id}-protocol`}
          label={t("provider.protocol")}
          className="w-full"
          disabled={busy}
          value={input.protocol}
          onValueChange={(protocol) => {
            setInput((current) => ({ ...current, protocol }));
          }}
          options={[
            { value: "openai", label: "OpenAI Responses" },
            { value: "openai-compat", label: "OpenAI Chat Completions" },
            { value: "anthropic", label: "Anthropic" },
          ]}
        />
      </div>
      <div className="flex flex-wrap justify-end gap-2 pt-1">
        <Button
          type="button"
          variant="ghost"
          onClick={onCancel}
          disabled={busy}
        >
          {t("common.cancel")}
        </Button>
        <Button type="submit" disabled={busy}>
          {busy ? t("provider.connecting") : t("provider.save")}
        </Button>
      </div>
    </form>
  );
}
