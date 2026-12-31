import {
  Blocks,
  KeyRound,
  SlidersHorizontal,
  TerminalIcon,
} from "lucide-react";
import { Reveal } from "./ui/reveal";
import { cn } from "cn";
import { useTranslation } from "react-i18next";
import { Section, SectionHeader } from "./ui/section";

const PROTOCOLS = [
  {
    id: "anthropic",
    icon: Blocks,
    name: "anthropic",
    base: "api.anthropic.com",
    env: "ANTHROPIC_API_KEY",
  },
  {
    id: "openai",
    icon: TerminalIcon,
    name: "openai",
    base: "api.openai.com",
    env: "OPENAI_API_KEY",
  },
  {
    id: "openaiCompat",
    icon: SlidersHorizontal,
    name: "openai-compat",
    base: "your-gateway",
    env: "OPENAI_API_KEY",
  },
] as const;

export function Providers() {
  const { t } = useTranslation();
  const YAML: Array<
    Array<{ text: string; tone?: "key" | "str" | "comment" | "num" }>
  > = [
    [{ text: "providers:" }],
    [{ text: "  - name: " }, { text: "anthropic", tone: "str" }],
    [{ text: "    protocol: " }, { text: "anthropic", tone: "str" }],
    [
      { text: "    base_url: " },
      { text: "https://api.anthropic.com", tone: "str" },
    ],
    [{ text: "    model: " }, { text: "claude-sonnet-4", tone: "str" }],
    [{ text: "    thinking: " }, { text: "high", tone: "str" }],
    [{ text: `    # ${t("providers.keyHint")}`, tone: "comment" }],
    [],
    [{ text: "permission_mode: " }, { text: "default", tone: "str" }],
    [],
    [{ text: "sandbox:" }],
    [{ text: "  enabled: " }, { text: "true", tone: "num" }],
    [{ text: "  auto_allow: " }, { text: "false", tone: "num" }],
  ];

  return (
    <Section id="providers" className="bg-brand-50/50 dark:bg-white/1.5">
      <SectionHeader
        eyebrow={t("providers.eyebrow")}
        title={
          <>
            {t("providers.titleA")}{" "}
            <span className="text-brand-500">
              {t("providers.titleHighlight")}
            </span>
          </>
        }
        description={t("providers.description")}
      />

      <div className="docs-container mt-14 grid grid-cols-1 gap-6 lg:grid-cols-2">
        <Reveal>
          <div className="flex flex-col gap-4">
            {PROTOCOLS.map((protocol, index) => (
              <div
                key={index}
                className="flex items-start gap-4 rounded-2xl border border-border bg-white p-5 dark:bg-white/2"
              >
                <span className="grid size-11 shrink-0 place-items-center rounded-xl bg-brand-500/12 text-brand-600 dark:bg-brand-400/12 dark:text-brand-300">
                  <protocol.icon aria-hidden="true" className="size-5" />
                </span>
                <div className="min-w-0">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="font-mono text-sm font-semibold text-foreground">
                      {protocol.name}
                    </span>
                    <span className="rounded-md bg-brand-500/10 px-2 py-0.5 font-mono text-[10px] text-zinc-500 dark:bg-white/6 dark:text-zinc-400">
                      {protocol.base}
                    </span>
                  </div>
                  <p className="mt-1.5 text-sm leading-relaxed text-muted-foreground">
                    {t(`providers.protocols.${protocol.id}.note`)}
                  </p>
                  <p className="mt-2 inline-flex items-center gap-1.5 font-mono text-[11px] text-zinc-400 dark:text-zinc-500">
                    <KeyRound aria-hidden="true" className="size-3" />
                    {protocol.env}
                  </p>
                </div>
              </div>
            ))}
          </div>
        </Reveal>

        <Reveal delay={0.1}>
          <div className="overflow-hidden rounded-2xl border border-brand-950/10 bg-brand-50/70 shadow-card dark:border-white/10 dark:bg-card dark:shadow-none">
            <div className="flex items-center justify-between border-b border-brand-950/10 px-5 py-3 dark:border-white/8">
              <span className="inline-flex items-center gap-2 font-mono text-[11px] text-zinc-500 dark:text-zinc-400">
                <span className="size-2 rounded-full bg-brand-500" />
                ~/.yukino/config.yaml
              </span>
              <span className="font-mono text-[10px] text-zinc-400 dark:text-zinc-600">
                yaml
              </span>
            </div>
            <pre className="overflow-x-auto px-5 py-5 font-mono text-[12.5px] leading-[1.75]">
              <code>
                {YAML.map((lineItems, lineIndex) => (
                  <div key={lineIndex} className="flex min-h-[1.4em]">
                    <span className="mr-4 w-6 shrink-0 text-right text-zinc-300 select-none dark:text-zinc-700">
                      {lineIndex + 1}
                    </span>
                    <span>
                      {lineItems.length === 0 ? (
                        <span>&nbsp;</span>
                      ) : (
                        lineItems.map((token, index) => (
                          <span
                            key={index}
                            className={cn(
                              "text-zinc-800 dark:text-zinc-200",
                              token.tone === "comment" &&
                                "text-zinc-400 italic dark:text-zinc-500",
                              token.tone === "str" &&
                                "text-accent-700 dark:text-accent-300",
                              token.tone === "num" &&
                                "text-g-yellow dark:text-[#fdd663]",
                              token.tone === "key" &&
                                "text-brand-700 dark:text-brand-300",
                            )}
                          >
                            {token.text}
                          </span>
                        ))
                      )}
                    </span>
                  </div>
                ))}
              </code>
            </pre>
          </div>
        </Reveal>
      </div>
    </Section>
  );
}
