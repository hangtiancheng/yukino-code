import { Reveal } from "./ui/reveal";
import { useComputed, useEffect, useRef, useSignal } from "@yukino.js/backbone";
import { cn } from "@/lib/cn";
import { printCommand, VERSION } from "@/lib/content";
import { t } from "@/lib/i18n";
import type { MessageKey } from "@/lib/i18n";
import { icon } from "@/lib/icon";
import { icons } from "@/lib/icons";
import {
  animateIn,
  usePanel,
  flipTo,
  prefersReducedMotion,
  reveal,
} from "@/lib/motion";
import {
  container,
  focusRing,
  gradientText,
  gridPattern,
  heading,
  line,
  muted,
} from "@/lib/styles";
import { Section, SectionHeader } from "./ui/section";

type SceneId = "refactor" | "ratelimit" | "darkmode" | "audit" | "goal";

type Step =
  | { kind: "thinking" }
  | { kind: "tool"; name: string; arg: string | (() => string) }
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
      { kind: "tool", name: "Goal", arg: () => t("showcase.goalBudget") },
      { kind: "tool", name: "ReadFile", arg: "src/config/loader.ts" },
      { kind: "tool", name: "EditFile", arg: "src/config/loader.ts" },
      { kind: "tool", name: "Bash", arg: "pnpm test" },
      { kind: "answer" },
    ],
  },
];

const TOOL_ICONS: Record<string, string> = {
  Grep: icons.search,
  Glob: icons.folderTree,
  ReadFile: icons.fileCode,
  EditFile: icons.pencilRuler,
  Bash: icons.terminal,
  EnterWorktree: icons.gitBranch,
  Agent: icons.bot,
  Goal: icons.target,
};

const TABS = [
  { id: "terminal", icon: icons.squareTerminal },
  { id: "browser", icon: icons.monitor },
  { id: "print", icon: icons.arrowRight },
] as const;

type TabId = (typeof TABS)[number]["id"];

const TAB_LABEL_KEY: Record<TabId, MessageKey> = {
  terminal: "showcase.tabTerminal",
  browser: "showcase.tabBrowser",
  print: "showcase.tabPrint",
};

function printLines() {
  return [
    {
      text: printCommand(),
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

function renderToolRow(step: Extract<VisibleStep, { kind: "tool" }>) {
  const iconName = TOOL_ICONS[step.name] ?? icons.wrench;
  return (
    <div
      data-step-row
      className="flex items-center gap-2.5 pl-5 font-mono text-[12.5px] sm:text-[13px]"
    >
      <span
        className={cn(
          "grid h-5 w-5 shrink-0 place-items-center rounded-md",
          step.live
            ? "bg-brand-500/15 text-brand-600 dark:bg-brand-400/15 dark:text-brand-300"
            : "bg-accent-500/12 text-accent-600 dark:bg-accent-400/12 dark:text-accent-400",
        )}
      >
        {step.live
          ? icon(icons.loaderCircle, "animate-spin-slow h-3 w-3")
          : icon(icons.check, "h-3 w-3")}
      </span>
      {icon(iconName, "h-3.5 w-3.5 shrink-0 text-zinc-400 dark:text-zinc-500")}
      <span className="font-semibold text-zinc-800 dark:text-zinc-200">
        {step.name}
      </span>
      <span className="truncate text-zinc-400 dark:text-zinc-500">
        {typeof step.arg === "function" ? step.arg() : step.arg}
      </span>
    </div>
  );
}

function TerminalPanel() {
  const sceneIndex = useSignal(0);
  const visible = useSignal<VisibleStep[]>(SCENES[0].steps);
  const typing = useSignal<number | null>(null);
  const scroller = useRef<HTMLDivElement>(null);
  const timer = useRef<number | undefined>(undefined);
  const scene = SCENES[sceneIndex.value];
  const prompt = t(`showcase.scenes.${scene.id}.prompt`);
  const text = useComputed(
    () => prompt.slice(0, typing.value ?? undefined),
    [prompt],
  );

  function* play(index: number) {
    while (true) {
      sceneIndex.value = index;
      const current = SCENES[index];
      if (prefersReducedMotion()) {
        typing.value = null;
        visible.value = current.steps;
        return;
      }
      const message = t(`showcase.scenes.${current.id}.prompt`);
      visible.value = [];
      typing.value = 0;
      yield 320;
      for (let i = 1; i <= message.length; i++) {
        typing.value = i;
        yield 30;
      }
      typing.value = null;
      yield 460;
      for (const step of current.steps) {
        visible.value = [
          ...visible.value,
          { ...step, live: step.kind === "tool" },
        ];
        yield step.kind === "tool" ? 720 : 1050;
        if (step.kind === "tool")
          visible.value = [...visible.value.slice(0, -1), step];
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

  useEffect(() => {
    if (prefersReducedMotion()) return;
    let started = false;
    const observer = new IntersectionObserver(
      ([entry]) => {
        window.clearTimeout(timer.current);
        if (!entry.isIntersecting) return;
        const next = started ? sceneIndex.peek() : 1;
        timer.current = window.setTimeout(
          () => selectScene(next),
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

  const steps = visible.value;
  useEffect(() => {
    const el = scroller.current!;
    el.scrollTop = el.scrollHeight;
    if (!steps.length || steps === scene.steps) return;
    const rows = el.querySelectorAll<HTMLElement>("[data-step-row]");
    const animation = animateIn(
      rows[rows.length - 1],
      { opacity: [0, 1], y: [6, 0] },
      { duration: 0.4 },
    );
    return () => animation.stop();
  }, [steps.length, scene]);
  return (
    <div className="relative">
      <div
        className={cn(
          "overflow-hidden rounded-2xl border bg-white shadow-card dark:bg-[#1e1f20] dark:shadow-none",
          line,
        )}
      >
        <div
          className={cn(
            "flex items-center gap-3 border-b bg-brand-50/70 px-4 py-3 dark:bg-white/2",
            line,
          )}
        >
          <div className="flex items-center gap-1.5">
            <span className="h-3 w-3 rounded-full bg-g-blue" />
            <span className="h-3 w-3 rounded-full bg-g-red" />
            <span className="h-3 w-3 rounded-full bg-g-yellow" />
          </div>
          <div className="flex flex-1 items-center justify-center gap-2 font-mono text-[11px] text-zinc-400 dark:text-zinc-500">
            {icon(icons.terminal, "h-3 w-3")}
            yukino — ~/acme-api
          </div>
          <div className="hidden items-center gap-1.5 sm:flex">
            {SCENES.map((_, index) => (
              <button
                type="button"
                aria-label={t("showcase.sceneAria", { n: index + 1 })}
                onClick={() => selectScene(index)}
                className={cn(
                  "h-1.5 rounded-full transition-all duration-300",
                  index === sceneIndex.value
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
          className="h-84 overflow-hidden px-4 py-5 font-mono text-[12.5px] leading-relaxed sm:h-92 sm:px-5 sm:text-[13px]"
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
              {useComputed(
                () =>
                  typing.value !== null ? (
                    <span className="ml-0.5 inline-block h-[1.05em] w-1.75 translate-y-0.5 animate-blink bg-brand-500 dark:bg-brand-400" />
                  ) : null,
                [],
              )}
            </span>
          </div>

          <div className="mt-4 space-y-2.5">
            {steps.map((step) => {
              if (step.kind === "thinking") {
                return (
                  <p
                    data-step-row
                    className="flex gap-2 pl-5 text-[12px] text-zinc-400 italic dark:text-zinc-500"
                  >
                    <span className="text-g-yellow not-italic">✻</span>
                    {t(`showcase.scenes.${scene.id}.thinking`)}
                  </p>
                );
              }
              if (step.kind === "tool") {
                return renderToolRow(step);
              }
              return (
                <p
                  data-step-row
                  className="flex gap-2 pl-5 text-zinc-700 dark:text-zinc-300"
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

        <div
          className={cn(
            "flex items-center justify-between gap-3 border-t bg-brand-50/70 px-4 py-2.5 font-mono text-[11px] text-zinc-400 dark:bg-white/2 dark:text-zinc-500",
            line,
          )}
        >
          <div className="flex items-center gap-3">
            <span className="inline-flex items-center gap-1.5 text-accent-600 dark:text-accent-300">
              <span className="h-1.5 w-1.5 rounded-full bg-accent-500" />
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

      <p className={cn("mt-4 text-center text-xs", muted)}>
        {t("showcase.captionA")} <span className="font-mono">yukino</span>{" "}
        {t("showcase.captionB")}
      </p>
    </div>
  );
}

function BrowserPanel() {
  return (
    <div
      className={cn(
        "overflow-hidden rounded-2xl border bg-white shadow-card dark:bg-[#1e1f20] dark:shadow-none",
        line,
      )}
    >
      <div
        className={cn(
          "flex items-center gap-3 border-b bg-brand-50/70 px-4 py-3 dark:bg-white/2",
          line,
        )}
      >
        <div className="flex items-center gap-1.5">
          <span className="h-3 w-3 rounded-full bg-g-blue" />
          <span className="h-3 w-3 rounded-full bg-g-red" />
          <span className="h-3 w-3 rounded-full bg-g-yellow" />
        </div>
        <div className="flex flex-1 items-center gap-2 rounded-lg border border-brand-950/10 bg-white px-3 py-1.5 font-mono text-[11px] text-zinc-400 dark:border-white/10 dark:bg-white/3 dark:text-zinc-500">
          <span className="text-accent-500">●</span>
          http://127.0.0.1:18888
        </div>
      </div>
      <div className="h-84 space-y-4 overflow-hidden px-6 py-6 sm:h-92">
        <div
          ref={reveal}
          data-reveal-y="12"
          className="ml-auto max-w-[75%] rounded-2xl rounded-tr-sm bg-brand-600 px-4 py-2.5 text-sm text-white dark:bg-brand-500"
        >
          {t("showcase.browserUser")}
        </div>
        <div
          ref={reveal}
          data-reveal-y="12"
          data-reveal-delay="0.15"
          className="max-w-[85%] space-y-3"
        >
          <div className="flex items-center gap-2 text-xs text-zinc-400">
            <span className="grid h-5 w-5 place-items-center rounded-md bg-brand-500/15 text-brand-500">
              {icon(icons.check, "h-3 w-3")}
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
  return (
    <div
      className={cn(
        "overflow-hidden rounded-2xl border bg-brand-50/70 shadow-card dark:bg-[#1e1f20] dark:shadow-none",
        "border-brand-950/10 dark:border-white/10",
      )}
    >
      <div
        className={cn(
          "flex items-center gap-3 border-b bg-white/60 px-4 py-3 dark:bg-white/2",
          "border-brand-950/10 dark:border-white/8",
        )}
      >
        <div className="flex items-center gap-1.5">
          <span className="h-3 w-3 rounded-full bg-g-blue" />
          <span className="h-3 w-3 rounded-full bg-g-red" />
          <span className="h-3 w-3 rounded-full bg-g-yellow" />
        </div>
        <div className="flex flex-1 items-center justify-center font-mono text-[11px] text-zinc-400 dark:text-zinc-500">
          ci — stream-json
        </div>
      </div>
      <div className="h-84 space-y-2 overflow-hidden px-5 py-5 font-mono text-[11.5px] leading-relaxed sm:h-92 sm:text-[12.5px]">
        {printLines().map((item, index) => (
          <div
            ref={reveal}
            data-reveal-x="-6"
            data-reveal-y="0"
            data-reveal-delay={String(index * 0.06)}
            className={cn(
              "truncate",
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
          <span className="h-1.5 w-1.5 rounded-full bg-accent-500" />
          exit 0 · 0.9s
        </div>
      </div>
    </div>
  );
}

export function TerminalShowcase() {
  const {
    active: tab,
    panel,
    select,
  } = usePanel<TabId>("terminal", {
    enter: 16,
    exit: -12,
    duration: 0.35,
    exitDuration: 0.2,
  });
  const list = useRef<HTMLDivElement>(null);
  const pill = useRef<HTMLSpanElement>(null);
  const previous = useRef<DOMRect | null>(null);

  useEffect(() => {
    const bar = pill.current!;
    const target = list.current!.querySelector<HTMLElement>(
      '[aria-selected="true"]',
    )!;
    const position = () => {
      bar.style.left = target.offsetLeft + "px";
      bar.style.width = target.offsetWidth + "px";
    };
    position();
    if (previous.current && !prefersReducedMotion())
      flipTo(bar, previous.current);
    previous.current = null;
    const resize = new ResizeObserver(position);
    resize.observe(list.current!);
    return () => resize.disconnect();
  }, [tab]);

  return (
    <Section id="showcase" className="overflow-hidden">
      <div className="pointer-events-none absolute inset-0" aria-hidden="true">
        <div
          className={cn(
            "absolute inset-0",
            gridPattern,
            "mask-[radial-gradient(ellipse_60%_50%_at_50%_50%,black,transparent)] [-webkit-mask-image:radial-gradient(ellipse_60%_50%_at_50%_50%,black,transparent)]",
          )}
        />
      </div>

      <SectionHeader
        eyebrow={t("showcase.eyebrow")}
        title={
          <>
            {t("showcase.titleA")}{" "}
            <span className={gradientText}>{t("showcase.titleHighlight")}</span>
          </>
        }
        description={t("showcase.description")}
      />

      <Reveal delay={0.1} className={cn(container, "relative mt-12")}>
        <div className="mb-6 flex justify-center">
          <div className="max-w-full overflow-x-auto">
            <div
              ref={list}
              data-tab-list
              className={cn(
                "relative inline-flex items-center gap-1 rounded-full border bg-white/70 p-1 backdrop-blur dark:bg-white/3",
                line,
              )}
              role="tablist"
              aria-label={t("showcase.tablistAria")}
            >
              <span
                ref={pill}
                data-tab-pill
                className="absolute top-1 bottom-1 rounded-full bg-brand-500/12 shadow-sm dark:bg-white/8"
                aria-hidden="true"
              />
              {TABS.map((item) => {
                const selected = item.id === tab;
                return (
                  <button
                    data-tab={item.id}
                    id={`showcase-tab-${item.id}`}
                    type="button"
                    role="tab"
                    aria-selected={selected}
                    aria-controls="showcase-panel"
                    onClick={() => {
                      previous.current = pill.current!.getBoundingClientRect();
                      void select(item.id);
                    }}
                    className={cn(
                      "relative inline-flex items-center gap-2 rounded-full px-3.5 py-1.5 text-sm font-medium whitespace-nowrap transition-colors sm:px-4",
                      focusRing,
                      selected
                        ? cn(heading)
                        : "text-zinc-500 hover:text-brand-900 dark:text-zinc-500 dark:hover:text-zinc-200",
                    )}
                  >
                    {icon(item.icon, "relative h-3.5 w-3.5")}
                    <span className="relative">
                      {t(TAB_LABEL_KEY[item.id])}
                    </span>
                  </button>
                );
              })}
            </div>
          </div>
        </div>

        <div
          ref={panel}
          data-tab-panel
          id="showcase-panel"
          role="tabpanel"
          aria-labelledby={`showcase-tab-${tab}`}
        >
          {tab === "terminal" ? <TerminalPanel /> : null}
          {tab === "browser" ? <BrowserPanel /> : null}
          {tab === "print" ? <PrintPanel /> : null}
        </div>
      </Reveal>
    </Section>
  );
}
