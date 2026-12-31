import { Badge } from "./ui/badge";
import { Minus, Plus } from "lucide-react";
import { Reveal } from "./ui/reveal";
import { faqIds } from "@/lib/content";
import { useTranslation } from "react-i18next";
import { Section } from "./ui/section";

export function Faq() {
  const { t } = useTranslation();
  return (
    <Section id="faq">
      <div className="docs-container grid grid-cols-1 gap-12 lg:grid-cols-[0.85fr_1.15fr]">
        <div className="lg:sticky lg:top-28 lg:self-start">
          <Reveal>
            <Badge>{t("faq.eyebrow")}</Badge>
            <h2 className="mt-5 text-3xl font-semibold tracking-[-0.03em] text-foreground sm:text-4xl">
              {t("faq.titleA")}
              <br />
              <span className="text-gradient">{t("faq.titleHighlight")}</span>
            </h2>
            <p className="mt-5 text-sm leading-relaxed text-muted-foreground sm:text-base">
              {t("faq.bodyA")}{" "}
              <code className="font-mono text-xs text-zinc-600 dark:text-zinc-300">
                /help
              </code>{" "}
              {t("faq.bodyB")}
            </p>
          </Reveal>
        </div>

        <div className="space-y-3">
          {faqIds.map((id, index) => (
            <Reveal key={id} delay={index * 0.05}>
              <details
                name="faq"
                open={index === 0}
                className="group overflow-hidden rounded-2xl border border-border bg-white transition-colors open:border-brand-500/30 open:bg-brand-500/4 dark:bg-white/2"
              >
                <summary className="flex w-full cursor-pointer list-none items-center justify-between gap-4 px-5 py-4 text-left focus-ring">
                  <span className="text-[15px] font-semibold text-foreground">
                    {t(`faq.items.${id}.question`)}
                  </span>
                  <span className="grid size-7 shrink-0 place-items-center rounded-full bg-brand-500/10 text-zinc-500 group-open:bg-brand-500 group-open:text-white">
                    <Plus
                      aria-hidden="true"
                      className="size-3.5 group-open:hidden"
                    />
                    <Minus
                      aria-hidden="true"
                      className="hidden size-3.5 group-open:block"
                    />
                  </span>
                </summary>
                <p className="px-5 pb-5 text-sm leading-relaxed text-muted-foreground motion-safe:group-open:animate-reveal">
                  {t(`faq.items.${id}.answer`)}
                </p>
              </details>
            </Reveal>
          ))}
        </div>
      </div>
    </Section>
  );
}
