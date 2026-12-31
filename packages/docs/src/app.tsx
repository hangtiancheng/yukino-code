import { TerminalShowcase } from "./components/terminal-showcase";
import { Agents } from "./components/agents";
import { Faq } from "./components/faq";
import { Features } from "./components/features";
import { Footer } from "./components/footer";
import { Hero } from "./components/hero";
import { Install } from "./components/install";
import { Modes } from "./components/modes";
import { Navbar } from "./components/navbar";
import { Providers } from "./components/providers";
import { Reference } from "./components/reference";
import { Safety } from "./components/safety";
import { ScrollProgress } from "./components/scroll-process";
import { ToolsShowcase } from "./components/tools-showcase";
import { Workflow } from "./components/workflow";
import { DOCS_URL, NPM_URL, REPO_URL } from "./lib/content";

export function App({ tabsHtml }: { tabsHtml: string }) {
  return (
    <div className="min-h-screen bg-background font-sans text-zinc-600 antialiased selection:bg-brand-500/30 dark:text-zinc-400 dark:selection:bg-brand-400/30">
      <ScrollProgress />
      <Navbar repoUrl={REPO_URL} />
      <main>
        <Hero docsUrl={DOCS_URL} />
        <TerminalShowcase tabsHtml={tabsHtml} />
        <Features />
        <Modes />
        <Workflow />
        <ToolsShowcase />
        <Providers />
        <Safety />
        <Agents />
        <Install />
        <Faq />
        <Reference />
      </main>
      <Footer repoUrl={REPO_URL} npmUrl={NPM_URL} />
    </div>
  );
}
