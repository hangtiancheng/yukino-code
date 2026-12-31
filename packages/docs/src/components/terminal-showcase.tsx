import { Tabs, TabsList, TabsTrigger, TabsContent } from "./ui/tabs";
import type { TFunction } from "i18next";
import {
  ArrowRight,
  Bot,
  Check,
  FileCode,
  FolderTree,
  GitBranch,
  LoaderCircle,
  Monitor,
  PencilRuler,
  SearchIcon,
  SquareTerminal,
  Target,
  TerminalIcon,
  Wrench,
  type LucideIcon,
} from "lucide-react";
import { Reveal } from "./ui/reveal";
import { useEffectEvent, useEffect, useRef, useState } from "react";
import { cn } from "cn";
import { printCommand, VERSION } from "@/lib/content";
import { useTranslation } from "react-i18next";
import type { MessageKey } from "@/lib/i18n";
import { Section, SectionHeader } from "./ui/section";

function prefersReducedMotion() {
  return window.matchMedia("(prefers-reduced-motion: reduce)").matches;
}

type SceneId = "refactor" | "ratelimit" | "darkmode" | "audit" | "goal";

type Step =
  | { kind: "thinking" }
  | { kind: "tool"; name: string; arg: string | { key: MessageKey } }
  | { kind: "answer" };

type VisibleStep = Step & { live?: boolean };

interface Scene {
  id: SceneId;
  steps: Step[];
  model: string;
  tokens: string;
  elapsed: string;
}

const SCENES: Scene[] = [
  {
    id: "refactor",
    model: "claude-sonnet-4",
    tokens: "18.4k",
    elapsed: "6.1s",
    steps: [
      { kind: "thinking" },
      { kind: "tool", name: "Grep", arg: '"verifyToken" · src' },
      { kind: "tool", name: "ReadFile", arg: "src/auth/session.ts" },
      { kind: "tool", name: "EditFile", arg: "src/auth/session.ts" },
      { kind: "tool", name: "Bash", arg: "pnpm test" },
      { kind: "answer" },
    ],
  },
  {
    id: "ratelimit",
    model: "gpt-5-codex",
    tokens: "9.2k",
    elapsed: "3.4s",
    steps: [
      { kind: "thinking" },
      { kind: "tool", name: "Grep", arg: '"rateLimit" · include *.ts' },
      { kind: "tool", name: "ReadFile", arg: "src/middleware/rate-limit.ts" },
      { kind: "answer" },
    ],
  },
  {
    id: "darkmode",
    model: "claude-opus-4",
    tokens: "27.8k",
    elapsed: "9.7s",
    steps: [
      { kind: "thinking" },
      { kind: "tool", name: "ReadFile", arg: "src/settings/Appearance.tsx" },
      { kind: "tool", name: "EditFile", arg: "src/settings/Appearance.tsx" },
      { kind: "tool", name: "EditFile", arg: "src/theme/provider.tsx" },
      { kind: "tool", name: "Bash", arg: "pnpm typecheck" },
      { kind: "answer" },
    ],
  },
  {
    id: "audit",
    model: "claude-sonnet-4",
    tokens: "41.3k",
    elapsed: "22.6s",
    steps: [
      { kind: "thinking" },
      { kind: "tool", name: "EnterWorktree", arg: "payments-audit" },
      {
        kind: "tool",
        name: "Agent",
        arg: "kind=teammate · security-auditor",
      },
      { kind: "tool", name: "Agent", arg: "kind=teammate · perf-auditor" },
      { kind: "answer" },
    ],
  },
  {
    id: "goal",
    model: "claude-sonnet-4",
    tokens: "63.9k",
    elapsed: "48.2s",
    steps: [
      { kind: "thinking" },
      { kind: "tool", name: "Goal", arg: { key: "showcase.goalBudget" } },
      { kind: "tool", name: "ReadFile", arg: "src/config/loader.ts" },
      { kind: "tool", name: "EditFile", arg: "src/config/loader.ts" },
      { kind: "tool", name: "Bash", arg: "pnpm test" },
      { kind: "answer" },
    ],
  },
];

const TOOL_ICONS: Record<string, LucideIcon> = {
  Grep: SearchIcon,
  Glob: FolderTree,
  ReadFile: FileCode,
  EditFile: PencilRuler,
  Bash: TerminalIcon,
  EnterWorktree: GitBranch,
  Agent: Bot,
  Goal: Target,
};

const TABS = [
  { id: "terminal", icon: SquareTerminal },
  { id: "browser", icon: Monitor },
  { id: "print", icon: ArrowRight },
] as const;

type TabId = (typeof TABS)[number]["id"];

const TAB_LABEL_KEY: Record<TabId, MessageKey> = {
  terminal: "showcase.tabTerminal",
  browser: "showcase.tabBrowser",
  print: "showcase.tabPrint",
};

function printLines(t: TFunction) {
  return [
    {
      text: printCommand(t),
      tone: "cmd",
    },
    {
      text: `{"type":"stream_text","text":${JSON.stringify(t("showcase.print.reading"))}}`,
      tone: "text",
    },
    {
      text: '{"type":"tool_use","tool":"ReadFile","args":{"file_path":"test/api.test.ts"}}',
      tone: "tool",
    },
    { text: '{"type":"tool_result","isError":false,"output":"…"}', tone: "ok" },
    {
      text: '{"type":"tool_use","tool":"EditFile","args":{"file_path":"src/api.ts"}}',
      tone: "tool",
    },
    {
      text: `{"type":"stream_text","text":${JSON.stringify(t("showcase.print.fixed"))}}`,
      tone: "text",
    },
    {
      text: '{"type":"usage","input_tokens":8421,"output_tokens":512}',
      tone: "muted",
    },
    { text: '{"type":"loop_complete","stopReason":"end_turn"}', tone: "ok" },
    {
      text: `{"type":"result","result":${JSON.stringify(t("showcase.print.result"))},"num_turns":3,"duration_ms":900}`,
      tone: "ok",
    },
  ] as const;
}

function ToolRow({ step }: { step: Extract<VisibleStep, { kind: "tool" }> }) {
  const { t } = useTranslation();
  const ToolIcon = TOOL_ICONS[step.name] ?? Wrench;
  return (
    <div className="flex items-center gap-2.5 pl-5 font-mono text-[12.5px] motion-safe:animate-reveal sm:text-[13px]">
      <span
        className={cn(
          "grid size-5 shrink-0 place-items-center rounded-md",
          step.live
            ? "bg-brand-500/15 text-brand-600 dark:bg-brand-400/15 dark:text-brand-300"
            : "bg-accent-500/12 text-accent-600 dark:bg-accent-400/12 dark:text-accent-400",
        )}
      >
        {step.live ? (
          <LoaderCircle
            aria-hidden="true"
            className="size-3 animate-spin-slow"
          />
        ) : (
          <Check aria-hidden="true" className="size-3" />
        )}
      </span>
      <ToolIcon
        aria-hidden="true"
        className="size-3.5 shrink-0 text-zinc-400 dark:text-zinc-500"
      />
      <span className="font-semibold text-zinc-800 dark:text-zinc-200">
        {step.name}
      </span>
      <span className="truncate text-zinc-400 dark:text-zinc-500">
        {typeof step.arg === "string" ? step.arg : t(step.arg.key)}
      </span>
    </div>
  );
}

function TerminalPanel() {
  const { t } = useTranslation();
  const [sceneIndex, setSceneIndex] = useState(0);
  const [steps, setSteps] = useState<VisibleStep[]>(SCENES[0].steps);
  const [typing, setTyping] = useState<number | null>(null);
  const scroller = useRef<HTMLDivElement>(null);
  const timer = useRef<number | undefined>(undefined);
  const scene = SCENES[sceneIndex];
  const prompt = t(`showcase.scenes.${scene.id}.prompt`);
  const text = prompt.slice(0, typing ?? undefined);

  function* play(index: number) {
    while (true) {
      setSceneIndex(index);
      const current = SCENES[index];
      if (prefersReducedMotion()) {
        setTyping(null);
        setSteps(current.steps);
        return;
      }
      const message = t(`showcase.scenes.${current.id}.prompt`);
      setSteps([]);
      setTyping(0);
      yield 320;
      for (let i = 1; i <= message.length; i++) {
        setTyping(i);
        yield 30;
      }
      setTyping(null);
      yield 460;
      for (const step of current.steps) {
        setSteps((previous) => [
          ...previous,
          { ...step, live: step.kind === "tool" },
        ]);
        yield step.kind === "tool" ? 720 : 1050;
        if (step.kind === "tool")
          setSteps((previous) => [...previous.slice(0, -1), step]);
        yield 160;
      }
      yield 4200;
      index = (index + 1) % SCENES.length;
    }
  }

  function selectScene(index: number) {
    window.clearTimeout(timer.current);
    const sequence = play(index);
    function advance() {
      const next = sequence.next();
      if (!next.done) timer.current = window.setTimeout(advance, next.value);
    }
    advance();
  }

  const resume = useEffectEvent((started: boolean) =>
    selectScene(started ? sceneIndex : 1),
  );
  useEffect(() => {
    if (prefersReducedMotion()) return;
    let started = false;
    const observer = new IntersectionObserver(
      ([entry]) => {
        window.clearTimeout(timer.current);
        if (!entry.isIntersecting) return;
        const restart = started;
        timer.current = window.setTimeout(
          () => resume(restart),
          started ? 400 : 3800,
        );
        started = true;
      },
      { threshold: 0.15 },
    );
    observer.observe(scroller.current!);
    return () => {
      window.clearTimeout(timer.current);
      observer.disconnect();
    };
  }, []);

  useEffect(() => {
    const el = scroller.current!;
    el.scrollTop = el.scrollHeight;
  }, [steps.length, scene]);
  return (
    <div className="relative">
      <div className="overflow-hidden rounded-2xl border border-border bg-card shadow-card dark:shadow-none">
        <div className="flex items-center gap-3 border-b border-border bg-brand-50/70 px-4 py-3 dark:bg-white/2">
          <div className="flex items-center gap-1.5">
            <span className="size-3 rounded-full bg-g-blue" />
            <span className="size-3 rounded-full bg-g-red" />
            <span className="size-3 rounded-full bg-g-yellow" />
          </div>
          <div className="flex flex-1 items-center justify-center gap-2 font-mono text-[11px] text-zinc-400 dark:text-zinc-500">
            <TerminalIcon aria-hidden="true" className="size-3" />
            yukino — ~/acme-api
          </div>
          <div className="hidden items-center gap-1.5 sm:flex no-js:hidden!">
            {SCENES.map((_, index) => (
              <button
                key={index}
                aria-pressed={index === sceneIndex}
                type="button"
                aria-label={t("showcase.sceneAria", { n: index + 1 })}
                onClick={() => selectScene(index)}
                className={cn(
                  "h-1.5 rounded-full transition-all duration-300",
                  index === sceneIndex
                    ? "w-5 bg-brand-500"
                    : "w-1.5 bg-zinc-300 hover:bg-zinc-400 dark:bg-zinc-700 dark:hover:bg-zinc-600",
                )}
              />
            ))}
          </div>
        </div>

        <div
          ref={scroller}
          data-terminal-scroll
          className="h-96 overflow-y-auto px-4 py-5 font-mono text-[12.5px] leading-relaxed sm:h-92 sm:px-5 sm:text-[13px] no-js:h-auto!"
        >
          <div className="mb-4 flex items-center gap-2 text-[11px] text-zinc-400 dark:text-zinc-600">
            <span className="inline-flex h-4 items-center rounded bg-brand-500/10 px-1.5 text-zinc-500 dark:bg-white/6 dark:text-zinc-400">
              yukino
            </span>
            <span>{VERSION}</span>
            <span>·</span>
            <span>{t("showcase.statusModel", { model: scene.model })}</span>
            <span>·</span>
            <span className="text-accent-600 dark:text-accent-300">
              ● {t("showcase.statusReady")}
            </span>
          </div>

          <div className="flex items-start gap-2">
            <span className="pt-0.5 text-brand-500 select-none dark:text-brand-400">
              ›
            </span>
            <span className="text-brand-950 dark:text-zinc-100">
              {text}
              {typing !== null ? (
                <span className="ml-0.5 inline-block h-[1.05em] w-1.75 translate-y-0.5 animate-blink bg-brand-500 dark:bg-brand-400" />
              ) : null}
            </span>
          </div>

          <div className="mt-4 space-y-2.5">
            {steps.map((step, index) => {
              if (step.kind === "thinking") {
                return (
                  <p
                    key={index}
                    className="flex gap-2 pl-5 text-[12px] text-zinc-400 italic motion-safe:animate-reveal dark:text-zinc-500"
                  >
                    <span className="text-g-yellow not-italic">✻</span>
                    {t(`showcase.scenes.${scene.id}.thinking`)}
                  </p>
                );
              }
              if (step.kind === "tool") {
                return <ToolRow key={index} step={step} />;
              }
              return (
                <p
                  key={index}
                  className="flex gap-2 pl-5 text-zinc-700 motion-safe:animate-reveal dark:text-zinc-300"
                >
                  <span className="text-brand-500 dark:text-brand-400">●</span>
                  <span className="font-sans text-[13px] leading-relaxed sm:text-sm">
                    {t(`showcase.scenes.${scene.id}.answer`)}
                  </span>
                </p>
              );
            })}
          </div>
        </div>

        <div className="flex items-center justify-between gap-3 border-t border-border bg-brand-50/70 px-4 py-2.5 font-mono text-[11px] text-zinc-400 dark:bg-white/2 dark:text-zinc-500">
          <div className="flex items-center gap-3">
            <span className="inline-flex items-center gap-1.5 text-accent-600 dark:text-accent-300">
              <span className="size-1.5 rounded-full bg-accent-500" />
              acceptEdits
            </span>
            <span>{t("showcase.statusSandboxOn")}</span>
          </div>
          <div className="flex items-center gap-3">
            <span>{t("showcase.statusTokens", { tokens: scene.tokens })}</span>
            <span>{scene.elapsed}</span>
            <span className="hidden sm:inline">{t("showcase.statusHint")}</span>
          </div>
        </div>
      </div>

      <p className="mt-4 text-center text-xs text-muted-foreground">
        {t("showcase.captionA")} <span className="font-mono">yukino</span>{" "}
        {t("showcase.captionB")}
      </p>
    </div>
  );
}

function BrowserPanel() {
  const { t } = useTranslation();
  return (
    <div className="overflow-hidden rounded-2xl border border-border bg-card shadow-card dark:shadow-none">
      <div className="flex items-center gap-3 border-b border-border bg-brand-50/70 px-4 py-3 dark:bg-white/2">
        <div className="flex items-center gap-1.5">
          <span className="size-3 rounded-full bg-g-blue" />
          <span className="size-3 rounded-full bg-g-red" />
          <span className="size-3 rounded-full bg-g-yellow" />
        </div>
        <div className="flex flex-1 items-center gap-2 rounded-lg border border-brand-950/10 bg-white px-3 py-1.5 font-mono text-[11px] text-zinc-400 dark:border-white/10 dark:bg-white/3 dark:text-zinc-500">
          <span className="text-accent-500">●</span>
          http://127.0.0.1:18888
        </div>
      </div>
      <div className="h-96 space-y-4 overflow-y-auto px-6 py-6 sm:h-92">
        <div className="ml-auto max-w-[75%] rounded-2xl rounded-tr-sm bg-brand-600 px-4 py-2.5 text-sm text-white motion-safe:animate-reveal dark:bg-brand-500">
          {t("showcase.browserUser")}
        </div>
        <div className="max-w-[85%] space-y-3 [animation-delay:150ms] motion-safe:animate-reveal">
          <div className="flex items-center gap-2 text-xs text-zinc-400">
            <span className="grid size-5 place-items-center rounded-md bg-brand-500/15 text-brand-500">
              <Check aria-hidden="true" className="size-3" />
            </span>
            EditFile · src/net/retry.ts
          </div>
          <div className="overflow-hidden rounded-xl border border-brand-950/10 font-mono text-xs dark:border-white/10">
            <div className="bg-g-red/10 px-3 py-1 text-g-red dark:text-[#f28b82]">
              - await fetch(url, opts)
            </div>
            <div className="bg-accent-500/10 px-3 py-1 text-accent-700 dark:text-accent-400">
              + await retry(() =&gt; fetch(url, opts), {"{ attempts: 3 }"})
            </div>
          </div>
          <p className="text-sm text-zinc-600 dark:text-zinc-400">
            {t("showcase.browserQuestion")}
          </p>
        </div>
      </div>
    </div>
  );
}

function PrintPanel() {
  const { t } = useTranslation();
  return (
    <div className="overflow-hidden rounded-2xl border border-brand-950/10 bg-brand-50/70 shadow-card dark:border-white/10 dark:bg-card dark:shadow-none">
      <div className="flex items-center gap-3 border-b border-brand-950/10 bg-white/60 px-4 py-3 dark:border-white/8 dark:bg-white/2">
        <div className="flex items-center gap-1.5">
          <span className="size-3 rounded-full bg-g-blue" />
          <span className="size-3 rounded-full bg-g-red" />
          <span className="size-3 rounded-full bg-g-yellow" />
        </div>
        <div className="flex flex-1 items-center justify-center font-mono text-[11px] text-zinc-400 dark:text-zinc-500">
          ci — stream-json
        </div>
      </div>
      <div className="h-84 space-y-2 overflow-hidden px-5 py-5 font-mono text-[11.5px] leading-relaxed sm:h-92 sm:text-[12.5px]">
        {printLines(t).map((item, index) => (
          <div
            key={index}
            style={{ animationDelay: index * 0.06 + "s" }}
            className={cn(
              "truncate motion-safe:animate-reveal",
              item.tone === "cmd" && "text-brand-950 dark:text-zinc-100",
              item.tone === "text" && "text-brand-600 dark:text-brand-300",
              item.tone === "tool" && "text-brand-700 dark:text-brand-300",
              item.tone === "ok" && "text-accent-600 dark:text-accent-400",
              item.tone === "muted" && "text-zinc-400 dark:text-zinc-500",
            )}
          >
            {item.tone === "cmd" ? (
              <span className="text-brand-600 dark:text-brand-400">$ </span>
            ) : null}
            {item.text}
          </div>
        ))}
        <div className="flex items-center gap-2 pt-2 text-zinc-400 dark:text-zinc-500">
          <span className="size-1.5 rounded-full bg-accent-500" />
          exit 0 · 0.9s
        </div>
      </div>
    </div>
  );
}

export function TerminalShowcase({ tabsHtml }: { tabsHtml: string }) {
  const { t } = useTranslation();
  return (
    <Section id="showcase" className="overflow-hidden">
      <div className="pointer-events-none absolute inset-0" aria-hidden="true">
        <div className="absolute inset-0 bg-grid mask-[radial-gradient(ellipse_60%_50%_at_50%_50%,black,transparent)] bg-size-[56px_56px] [-webkit-mask-image:radial-gradient(ellipse_60%_50%_at_50%_50%,black,transparent)]" />
      </div>

      <SectionHeader
        eyebrow={t("showcase.eyebrow")}
        title={
          <>
            {t("showcase.titleA")}{" "}
            <span className="text-gradient">
              {t("showcase.titleHighlight")}
            </span>
          </>
        }
        description={t("showcase.description")}
      />

      <Reveal delay={0.1} className="relative docs-container mt-12">
        <div
          id="terminal-demo"
          dangerouslySetInnerHTML={{ __html: tabsHtml }}
        />
      </Reveal>
    </Section>
  );
}

export function TerminalTabs() {
  const { t } = useTranslation();
  return (
    <Tabs defaultValue="terminal">
      <div className="flex overflow-x-auto no-js:hidden">
        <TabsList className="mx-auto" aria-label={t("showcase.tablistAria")}>
          {TABS.map((item) => (
            <TabsTrigger key={item.id} value={item.id} data-tab={item.id}>
              <item.icon
                aria-hidden="true"
                className="hidden size-3.5 min-[380px]:block"
              />
              {t(TAB_LABEL_KEY[item.id])}
            </TabsTrigger>
          ))}
        </TabsList>
      </div>
      <TabsContent value="terminal">
        <TerminalPanel />
      </TabsContent>
      <TabsContent value="browser">
        <BrowserPanel />
      </TabsContent>
      <TabsContent value="print">
        <PrintPanel />
      </TabsContent>
    </Tabs>
  );
}
