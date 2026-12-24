import type { WindowMode } from "@shared/ipc-types";
import {
  ChevronDownIcon,
  CopyIcon,
  MinusIcon,
  SnowflakeIcon,
  SquareIcon,
  XIcon,
} from "lucide-react";
import { useEffect, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";

export function WindowFrame({
  children,
}: {
  children: ReactNode;
}): React.JSX.Element {
  const { t } = useTranslation();

  const [mode, setMode] = useState<WindowMode>("normal");
  useEffect(() => window.electronApi.onWindowMode(setMode), []);

  const maximizeLabel =
    mode === "fullscreen"
      ? t("window.exitFullScreen")
      : mode === "maximized"
        ? t("window.restore")
        : t("window.maximize");

  return (
    <div
      className="window-frame flex h-full min-w-0 flex-col"
      data-window-mode={mode}
    >
      <div className="window-titlebar">
        <button
          type="button"
          className="window-brand"
          aria-label={t("window.menu")}
          aria-haspopup="menu"
          title={t("window.menu")}
          onClick={(event) => {
            const { left, bottom } =
              event.currentTarget.getBoundingClientRect();
            window.electronApi.openApplicationMenu(left, bottom);
          }}
        >
          <SnowflakeIcon aria-hidden="true" strokeWidth={1.75} />
          Yukino
          <ChevronDownIcon aria-hidden="true" className="window-menu-chevron" />
        </button>
        <div
          className="window-controls"
          role="group"
          aria-label={t("window.controls")}
        >
          <button
            type="button"
            aria-label={t("window.minimize")}
            title={t("window.minimize")}
            onClick={() => {
              window.electronApi.controlWindow("minimize");
            }}
          >
            <MinusIcon aria-hidden="true" />
          </button>
          <button
            type="button"
            aria-label={maximizeLabel}
            title={maximizeLabel}
            onClick={() => {
              window.electronApi.controlWindow("toggle-maximize");
            }}
          >
            {mode === "normal" ? (
              <SquareIcon aria-hidden="true" />
            ) : (
              <CopyIcon aria-hidden="true" />
            )}
          </button>
          <button
            type="button"
            className="window-close"
            aria-label={t("window.close")}
            title={t("window.close")}
            onClick={() => {
              window.electronApi.controlWindow("close");
            }}
          >
            <XIcon aria-hidden="true" />
          </button>
        </div>
      </div>
      <div className="min-h-0 flex-1">{children}</div>
    </div>
  );
}
