import { View } from "@yukino.js/backbone";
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
import { TerminalShowcase } from "./components/terminal-showcase";
import { ToolsShowcase } from "./components/tools-showcase";
import { Workflow } from "./components/workflow";
import { DOCS_URL, NPM_URL, REPO_URL } from "./lib/content";
import { page } from "./lib/styles";

export class App extends View {
  protected override render() {
    return (
      <div className={page}>
        <this.Outlet view={ScrollProgress} props={{}} />
        <this.Outlet view={Navbar} props={{ repoUrl: REPO_URL }} />
        <main>
          <this.Outlet view={Hero} props={{ docsUrl: DOCS_URL }} />
          <this.Outlet view={TerminalShowcase} props={{}} />
          <Features />
          <Modes />
          <Workflow />
          <ToolsShowcase />
          <Providers />
          <this.Outlet view={Safety} props={{}} />
          <this.Outlet view={Agents} props={{}} />
          <this.Outlet view={Install} props={{}} />
          <this.Outlet view={Faq} props={{}} />
          <Reference />
        </main>
        <Footer repoUrl={REPO_URL} npmUrl={NPM_URL} />
      </div>
    );
  }
}
