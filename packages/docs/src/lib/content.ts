import {
  Activity,
  Blocks,
  Bot,
  Braces,
  BrainCircuit,
  Cable,
  CommandIcon,
  Download,
  FileCode,
  FileText,
  FolderTree,
  GitBranch,
  GlobeIcon,
  HardDrive,
  HistoryIcon,
  Inbox,
  ListChecks,
  ListTree,
  Monitor,
  MousePointerClick,
  NetworkIcon,
  PencilRuler,
  Plug,
  SearchIcon,
  ServerIcon,
  ShieldAlert,
  ShieldCheck,
  Sparkle,
  Sparkles,
  SquareTerminal,
  Target,
  TerminalIcon,
  Users,
  WorkflowIcon,
  Wrench,
  X,
  Zap,
  type LucideIcon,
} from "lucide-react";
import type { TFunction } from "i18next";
import type { MessageKey } from "./i18n";

export const REPO_URL = "https://github.com/hangtiancheng/yukino-code";
export const NPM_URL = "https://www.npmjs.com/package/@yukino.js/yukino";
export const DOCS_URL = "#reference";
export const VERSION = `v${__YUKINO_VERSION__}`;

export type InstallMethodId = "curl" | "powershell" | "npm" | "pnpm" | "go";

export interface InstallMethod {
  id: InstallMethodId;
  label: string;
  command: string;
}

export const INSTALL_METHODS: InstallMethod[] = [
  {
    id: "curl",
    label: "curl",
    command:
      "curl -fsSL https://raw.githubusercontent.com/hangtiancheng/yukino-code/main/install.sh | bash",
  },
  {
    id: "powershell",
    label: "PowerShell",
    command:
      "& ([scriptblock]::Create((Invoke-RestMethod https://raw.githubusercontent.com/hangtiancheng/yukino-code/main/install.ps1)))",
  },
  { id: "npm", label: "npm", command: "npm i -g @yukino.js/yukino" },
  { id: "pnpm", label: "pnpm", command: "pnpm add -g @yukino.js/yukino" },
  {
    id: "go",
    label: "Go",
    command:
      "go install github.com/hangtiancheng/yukino-code/apps/yukino/cmd/yukino@latest",
  },
];

export type QuickCommandId = "tui" | "print" | "remote";

export interface QuickCommand {
  id: QuickCommandId;
  command: string;
  tone: "brand" | "accent" | "neutral";
}

export function printCommand(t: TFunction) {
  return `yukino -p "${t("showcase.print.prompt")}" --output-format stream-json`;
}

export function quickCommands(t: TFunction): QuickCommand[] {
  return [
    { id: "tui", command: "yukino", tone: "brand" },
    {
      id: "print",
      command: printCommand(t),
      tone: "accent",
    },
    { id: "remote", command: "yukino --remote :18888", tone: "neutral" },
  ];
}

type NavLinkId =
  | "features"
  | "modes"
  | "workflow"
  | "tools"
  | "providers"
  | "safety"
  | "agents"
  | "install"
  | "docs";

export interface NavLink {
  id: NavLinkId;
  href: string;
}

export const navLinks: NavLink[] = [
  { id: "features", href: "#features" },
  { id: "modes", href: "#modes" },
  { id: "workflow", href: "#workflow" },
  { id: "tools", href: "#tools" },
  { id: "providers", href: "#providers" },
  { id: "safety", href: "#safety" },
  { id: "agents", href: "#agents" },
  { id: "docs", href: DOCS_URL },
];

type FeatureId =
  | "multiProvider"
  | "terminalUi"
  | "toolbelt"
  | "safety"
  | "memory"
  | "sessions"
  | "skills"
  | "multiAgent"
  | "mcp"
  | "planMode"
  | "codeReview"
  | "rewind"
  | "background"
  | "hooks"
  | "ide"
  | "observability"
  | "a2a"
  | "library"
  | "goals"
  | "automation"
  | "projectResources"
  | "cacheWarming";

export interface Feature {
  id: FeatureId;
  icon: LucideIcon;
  span?: "wide";
  accent?: "brand" | "accent" | "neutral";
  decor?: "providers" | "tools" | "sandbox" | "teammates" | "obs";
}

export const features: Feature[] = [
  {
    id: "multiProvider",
    icon: NetworkIcon,
    span: "wide",
    accent: "brand",
    decor: "providers",
  },
  { id: "terminalUi", icon: SquareTerminal, accent: "accent" },
  { id: "toolbelt", icon: Wrench, accent: "neutral", decor: "tools" },
  {
    id: "safety",
    icon: ShieldCheck,
    span: "wide",
    accent: "brand",
    decor: "sandbox",
  },
  { id: "memory", icon: BrainCircuit, accent: "accent" },
  { id: "sessions", icon: HardDrive, accent: "neutral" },
  { id: "skills", icon: Sparkles, accent: "brand" },
  {
    id: "multiAgent",
    icon: Users,
    span: "wide",
    accent: "accent",
    decor: "teammates",
  },
  { id: "mcp", icon: Cable, accent: "neutral" },
  { id: "planMode", icon: ListTree, accent: "brand" },
  { id: "codeReview", icon: PencilRuler, accent: "accent" },
  { id: "rewind", icon: HistoryIcon, accent: "neutral" },
  { id: "background", icon: ServerIcon, accent: "brand" },
  { id: "hooks", icon: Zap, accent: "accent" },
  { id: "ide", icon: Monitor, accent: "neutral" },
  {
    id: "observability",
    icon: CommandIcon,
    span: "wide",
    accent: "brand",
    decor: "obs",
  },
  { id: "a2a", icon: NetworkIcon, accent: "accent" },
  { id: "library", icon: Blocks, accent: "neutral" },
  { id: "goals", icon: Target, accent: "brand" },
  { id: "automation", icon: WorkflowIcon, accent: "accent" },
  { id: "projectResources", icon: FolderTree, accent: "neutral" },
  { id: "cacheWarming", icon: Activity, accent: "brand" },
];

export interface ObsBadge {
  id: "otel" | "langfuse" | "sentry";
  name: string;
}

export const observabilityList: ObsBadge[] = [
  { id: "otel", name: "OpenTelemetry" },
  { id: "langfuse", name: "Langfuse" },
  { id: "sentry", name: "Sentry" },
];

export type RunModeId = "tui" | "print" | "remote" | "rpc" | "acp" | "a2a";

export interface RunMode {
  id: RunModeId;
  icon: LucideIcon;
  command: string;
  default?: boolean;
}

export const runModes: RunMode[] = [
  { id: "tui", icon: SquareTerminal, command: "yukino", default: true },
  {
    id: "print",
    icon: FileText,
    command: 'yukino -p "…" --output-format stream-json',
  },
  { id: "remote", icon: Monitor, command: "yukino --remote :18888" },
  {
    id: "rpc",
    icon: Braces,
    command: "yukino --rpc",
  },
  { id: "acp", icon: Plug, command: "yukino --acp" },
  { id: "a2a", icon: NetworkIcon, command: "yukino --a2a" },
];

type ToolGroup =
  "Files" | "Shell" | "Search" | "Orchestrate" | "Teams" | "Integrate";

export interface ToolItem {
  name: string;
  icon: LucideIcon;
  group: ToolGroup;
}

export const tools: ToolItem[] = [
  { name: "ReadFile", icon: FileCode, group: "Files" },
  { name: "WriteFile", icon: FileCode, group: "Files" },
  { name: "EditFile", icon: PencilRuler, group: "Files" },
  { name: "ApplyPatch", icon: FileCode, group: "Files" },
  { name: "Bash", icon: SquareTerminal, group: "Shell" },
  { name: "PowerShell", icon: SquareTerminal, group: "Shell" },
  { name: "Glob", icon: FolderTree, group: "Search" },
  { name: "Grep", icon: SearchIcon, group: "Search" },
  { name: "WebFetch", icon: GlobeIcon, group: "Search" },
  { name: "ToolSearch", icon: SearchIcon, group: "Search" },
  { name: "Agent", icon: Bot, group: "Orchestrate" },
  { name: "Workflow", icon: WorkflowIcon, group: "Orchestrate" },
  { name: "CodeMode", icon: Braces, group: "Orchestrate" },
  { name: "Goal", icon: Target, group: "Orchestrate" },
  { name: "AskUserQuestion", icon: Users, group: "Orchestrate" },
  { name: "TodoWrite", icon: ListChecks, group: "Orchestrate" },
  { name: "TaskOutput", icon: Activity, group: "Orchestrate" },
  { name: "EnterWorktree", icon: GitBranch, group: "Orchestrate" },
  { name: "ExitWorktree", icon: GitBranch, group: "Orchestrate" },
  { name: "EnterPlanMode", icon: ListTree, group: "Orchestrate" },
  { name: "ExitPlanMode", icon: ListTree, group: "Orchestrate" },
  { name: "SyntheticOutput", icon: FileText, group: "Orchestrate" },
  { name: "TeamCreate", icon: Users, group: "Teams" },
  { name: "SendMessage", icon: Inbox, group: "Teams" },
  { name: "TeamList", icon: Users, group: "Teams" },
  { name: "TeamDelete", icon: Users, group: "Teams" },
  { name: "TaskStop", icon: X, group: "Teams" },
  { name: "McpCall", icon: Plug, group: "Integrate" },
  { name: "McpResources", icon: FolderTree, group: "Integrate" },
  { name: "McpReadResource", icon: FileText, group: "Integrate" },
  { name: "LoadSkill", icon: Sparkles, group: "Integrate" },
  { name: "InstallSkill", icon: Download, group: "Integrate" },
  { name: "ComputerUse", icon: MousePointerClick, group: "Integrate" },
];

export type StatId = "protocols" | "tools" | "modes" | "context";

export interface Stat {
  id: StatId;
  value: string;
}

export const stats: Stat[] = [
  { id: "protocols", value: "3" },
  { id: "tools", value: String(tools.length) },
  { id: "modes", value: String(runModes.length) },
  { id: "context", value: "1M" },
];

export type PermissionModeId =
  "default" | "acceptEdits" | "plan" | "bypassPermissions";

export interface PermissionMode {
  id: PermissionModeId;
  name: string;
  mode: string;
  icon: LucideIcon;
}

export const permissionModes: PermissionMode[] = [
  { id: "default", name: "default", mode: "default", icon: ShieldCheck },
  {
    id: "acceptEdits",
    name: "acceptEdits",
    mode: "acceptEdits",
    icon: Zap,
  },
  { id: "plan", name: "plan", mode: "plan", icon: ListTree },
  {
    id: "bypassPermissions",
    name: "bypassPermissions",
    mode: "bypassPermissions",
    icon: ShieldAlert,
  },
];

export const slashCommands = [
  "login",
  "provider",
  "model",
  "plan",
  "goal",
  "compact",
  "clear",
  "resume",
  "rewind",
  "memory",
  "skills",
  "skill",
  "worktree",
  "review",
  "sandbox",
  "mcp",
  "thinking",
  "status",
  "tree",
  "settings",
  "reload",
  "ultra-code",
  "workflows",
  "retry",
  "warming",
  "help",
] as const;

type WorkflowStepId = "connect" | "describe" | "approve" | "ship";

export interface WorkflowStep {
  step: string;
  id: WorkflowStepId;
  icon: LucideIcon;
}

export const workflowSteps: WorkflowStep[] = [
  { step: "01", id: "connect", icon: Plug },
  { step: "02", id: "describe", icon: TerminalIcon },
  { step: "03", id: "approve", icon: ShieldCheck },
  { step: "04", id: "ship", icon: GitBranch },
];

type ShortcutId =
  "ctrlC" | "ctrlO" | "downArrow" | "ctrlB" | "ctrlV" | "shiftTab";

export interface Shortcut {
  id: ShortcutId;
  term: string;
}

export const shortcuts: Shortcut[] = [
  { id: "ctrlC", term: "Ctrl+C" },
  { id: "ctrlO", term: "Ctrl+O" },
  { id: "downArrow", term: "↓" },
  { id: "ctrlB", term: "Ctrl+B" },
  { id: "ctrlV", term: "Ctrl+V" },
  { id: "shiftTab", term: "Shift+Tab" },
];

type AgentCardId = "generalPurpose" | "plan" | "explore" | "review";

export interface AgentCard {
  name: string;
  id: AgentCardId;
  icon: LucideIcon;
}

export const agentCards: AgentCard[] = [
  { name: "general-purpose", id: "generalPurpose", icon: Bot },
  { name: "plan", id: "plan", icon: ListTree },
  { name: "explore", id: "explore", icon: SearchIcon },
  { name: "review", id: "review", icon: PencilRuler },
];

export const faqIds = [
  "providers",
  "planMode",
  "goal",
  "sandbox",
  "data",
  "headless",
  "ide",
  "scrollback",
  "hooks",
  "teammates",
  "delegation",
  "skills",
  "memory",
  "telemetry",
  "a2a",
] as const;

type ProtocolId = "anthropic" | "openai" | "openaiCompat";

export interface Protocol {
  id: ProtocolId;
  icon: LucideIcon;
  name: string;
}

export const providerList: Protocol[] = [
  { id: "anthropic", icon: Sparkle, name: "anthropic" },
  { id: "openai", icon: Sparkle, name: "openai" },
  { id: "openaiCompat", icon: Sparkle, name: "openai-compat" },
];

type FooterColumnId = "product" | "developers" | "resources";

interface FooterLink {
  labelKey: MessageKey;
  href: string;
}

export interface FooterColumn {
  id: FooterColumnId;
  links: FooterLink[];
}

export const footerColumns: FooterColumn[] = [
  {
    id: "product",
    links: [
      { labelKey: "nav.features", href: "#features" },
      { labelKey: "nav.workflow", href: "#workflow" },
      { labelKey: "nav.tools", href: "#tools" },
      { labelKey: "nav.safety", href: "#safety" },
      { labelKey: "nav.agents", href: "#agents" },
      { labelKey: "nav.install", href: "#install" },
    ],
  },
  {
    id: "developers",
    links: [
      { labelKey: "footer.links.documentation", href: DOCS_URL },
      { labelKey: "footer.links.npmPackage", href: NPM_URL },
      { labelKey: "footer.links.github", href: REPO_URL },
    ],
  },
  {
    id: "resources",
    links: [
      { labelKey: "footer.links.releases", href: `${REPO_URL}/releases` },
      {
        labelKey: "footer.links.license",
        href: `${REPO_URL}/blob/main/LICENSE`,
      },
    ],
  },
];
