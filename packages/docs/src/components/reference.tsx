import chapters from "virtual:yukino-reference";
import { cn } from "@/lib/cn";
import { container, focusRing, heading, muted } from "@/lib/styles";
import { Section } from "./ui/section";

export function Reference() {
  return (
    <Section
      id="reference"
      className="border-t border-zinc-200 dark:border-white/10"
    >
      <div className={container}>
        <h2
          className={cn(
            "text-3xl font-semibold tracking-tight sm:text-4xl",
            heading,
          )}
        >
          Yukino documentation
        </h2>
        <p className={cn("mt-4 max-w-2xl leading-relaxed", muted)}>
          Set up your first session, configure the agent, or integrate it into
          your own application.
        </p>
        <div className="mt-8 grid gap-8 lg:grid-cols-[15rem_minmax(0,1fr)]">
          <nav
            aria-label="Documentation chapters"
            className="min-w-0 rounded-2xl border border-zinc-200 bg-white/80 p-4 lg:sticky lg:top-24 lg:max-h-[calc(100dvh-8rem)] lg:self-start lg:overflow-y-auto dark:border-white/10 dark:bg-white/3"
          >
            <ul className="grid gap-1 sm:grid-cols-2 lg:grid-cols-1">
              {chapters.map(({ id, title, topics }) => (
                <li key={id}>
                  <a
                    href={`#${id}`}
                    className={cn(
                      "block rounded-md px-2 py-1.5 text-sm font-semibold hover:text-brand-600 dark:hover:text-brand-300",
                      focusRing,
                    )}
                  >
                    {title}
                  </a>
                  {topics.length > 0 ? (
                    <ul className="ml-2 border-l border-zinc-200 pl-1 dark:border-white/10">
                      {topics.map((topic) => (
                        <li key={topic.id}>
                          <a
                            href={`#${topic.id}`}
                            className={cn(
                              "block rounded-md px-2 py-1 text-xs hover:text-brand-600 dark:hover:text-brand-300",
                              muted,
                              focusRing,
                            )}
                          >
                            {topic.title}
                          </a>
                        </li>
                      ))}
                    </ul>
                  ) : null}
                </li>
              ))}
            </ul>
          </nav>
          <div className="reference-content min-w-0">
            {chapters.map(({ id, html }) => (
              <article
                key={id}
                ref={(element) => {
                  if (element) element.innerHTML = html;
                }}
              />
            ))}
          </div>
        </div>
      </div>
    </Section>
  );
}
