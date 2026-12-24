import { useTranslation } from "react-i18next";
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from "@renderer/components/ui/collapsible";
import { ChevronRightIcon } from "lucide-react";

export function ErrorDetails({
  children,
}: {
  children: string;
}): React.JSX.Element {
  const { t } = useTranslation();

  return (
    <Collapsible className="w-full max-w-full min-w-0 wrap-anywhere [&_pre]:mt-2.5 [&_pre]:max-h-40 [&_pre]:overflow-auto [&_pre]:rounded-[6px] [&_pre]:bg-muted [&_pre]:p-3 [&_pre]:text-[11px] [&_pre]:wrap-anywhere [&_pre]:whitespace-pre-wrap [&_pre]:text-muted-foreground [&_pre]:select-text">
      <CollapsibleTrigger className="group flex items-center gap-1.5 text-xs text-muted-foreground">
        <ChevronRightIcon className="size-3 transition-transform group-data-panel-open:rotate-90" />
        {t("common.details")}
      </CollapsibleTrigger>
      <CollapsibleContent>
        <pre>{children}</pre>
      </CollapsibleContent>
    </Collapsible>
  );
}
