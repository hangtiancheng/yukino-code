import chapters from "virtual:yukino-reference";
import { useTranslation } from "react-i18next";
import { Section } from "./ui/section";

export function Reference() {
  const { t } = useTranslation();
  return (
    <Section
      id="reference"
      className="border-t border-zinc-200 dark:border-white/10"
    >
      <div className="docs-container">
        <h2 className="text-3xl font-semibold tracking-tight text-foreground sm:text-4xl">
          {t("reference.title")}
        </h2>
        <p className="mt-4 max-w-2xl leading-relaxed text-muted-foreground">
          {t("reference.description")}
        </p>
        <div className="mt-8 grid gap-8 lg:grid-cols-[15rem_minmax(0,1fr)]">
          <nav
            aria-label={t("reference.chapters")}
            className="min-w-0 rounded-2xl border border-zinc-200 bg-white/80 p-4 lg:sticky lg:top-24 lg:max-h-[calc(100dvh-8rem)] lg:self-start lg:overflow-y-auto dark:border-white/10 dark:bg-white/3"
          >
            <ul className="grid gap-1 sm:grid-cols-2 lg:grid-cols-1">
              {chapters.map(({ id, title, topics }) => (
                <li key={id}>
                  <a
                    href={`#${id}`}
                    className="block rounded-md px-2 py-1.5 text-sm font-semibold focus-ring hover:text-brand-600 dark:hover:text-brand-300"
                  >
                    {title}
                  </a>
                  {topics.length > 0 ? (
                    <ul className="ml-2 border-l border-zinc-200 pl-1 dark:border-white/10">
                      {topics.map((topic) => (
                        <li key={topic.id}>
                          <a
                            href={`#${topic.id}`}
                            className="block rounded-md px-2 py-1 text-xs text-muted-foreground focus-ring hover:text-brand-600 dark:hover:text-brand-300"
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
                className="border-b border-border py-10 first:pt-0"
                key={id}
                dangerouslySetInnerHTML={{ __html: html }}
              />
            ))}
          </div>
        </div>
      </div>
    </Section>
  );
}
