import { useState } from "react";
import {
  AiIcon, CopyIcon, DevicesIcon, DockerIcon, DownloadIcon, GearIcon, HistoryIcon, HomeIcon, LogsIcon,
  MoonIcon, PortsIcon, RefreshIcon, SunIcon,
} from "../icons";
import { LOCALES, useI18n, useT, type Key, type Locale } from "../i18n";
import type { Theme } from "../theme";

export type View = "home" | "ports" | "docker" | "devices" | "ai" | "history" | "logs" | "settings";

const VIEWS = [
  { id: "home", label: "nav.home", title: "nav.home", Icon: HomeIcon },
  { id: "ports", label: "nav.ports", title: "ports.title", Icon: PortsIcon },
  { id: "docker", label: "nav.docker", title: "nav.docker", Icon: DockerIcon },
  { id: "devices", label: "devices.title", title: "devices.title", Icon: DevicesIcon },
  { id: "ai", label: "ai.title", title: "ai.title", Icon: AiIcon },
  { id: "history", label: "nav.history", title: "history.title", Icon: HistoryIcon },
  { id: "logs", label: "nav.logs", title: "logs.title", Icon: LogsIcon },
  { id: "settings", label: "nav.settings", title: "nav.settings", Icon: GearIcon },
] satisfies { id: View; label: Key; title: Key; Icon: typeof PortsIcon }[];

export function Sidebar({
  view,
  onView,
  canStreamLogs,
  showDevices,
  showAi,
  lanIp,
}: {
  view: View;
  onView: (view: View) => void;
  canStreamLogs: boolean;
  showDevices: boolean;
  showAi: boolean;
  lanIp: string | null;
}) {
  const t = useT();
  const visible = VIEWS.filter(({ id }) =>
    (id !== "logs" || canStreamLogs) &&
    (id !== "devices" || showDevices) &&
    (id !== "ai" || showAi),
  );

  return (
    <aside className="sidebar">
      <div className="wordmark" aria-label="PortBeacon">
        <img className="brand-icon" src="/portbeacon-logo.svg" width={30} height={30} alt="" />
        <span className="wordmark__name">PortBeacon</span>
      </div>
      <nav className="sidebar__nav" aria-label={t("nav.view")}>
        {visible.map(({ id, label, Icon }) => (
          <button
            key={id}
            className={id === "settings" ? "nav-link nav-link--settings" : "nav-link"}
            aria-current={view === id ? "page" : undefined}
            title={t(label)}
            onClick={() => onView(id)}
          >
            <Icon />
            <span className="nav-link__label">{t(label)}</span>
          </button>
        ))}
      </nav>
      {lanIp && <LanAddress ip={lanIp} />}
    </aside>
  );
}

export function PageHeader({
  view,
  theme,
  onTheme,
  onRefresh,
  onExport,
  refreshing,
}: {
  view: View;
  theme: Theme;
  onTheme: (theme: Theme) => void;
  onRefresh: () => void;
  onExport: () => void;
  refreshing: boolean;
}) {
  const { t, locale, setLocale } = useI18n();
  const active = VIEWS.find(({ id }) => id === view) ?? VIEWS[0];
  const themeLabel = t(theme === "dark" ? "toolbar.toLight" : "toolbar.toDark");

  return (
    <header className="page-header">
      <h1 id="page-title">{t(active.title)}</h1>
      <div className="page-header__tools">
        <select
          className="select page-header__locale"
          value={locale}
          onChange={(e) => setLocale(e.target.value as Locale)}
          aria-label={t("toolbar.language")}
          title={t("toolbar.language")}
        >
          {Object.entries(LOCALES).map(([tag, { name }]) => (
            <option key={tag} value={tag}>{name}</option>
          ))}
        </select>
        <button
          className="btn btn--icon btn--ghost"
          onClick={() => onTheme(theme === "dark" ? "light" : "dark")}
          aria-label={themeLabel}
          title={themeLabel}
        >
          {theme === "dark" ? <SunIcon /> : <MoonIcon />}
        </button>
        {view !== "settings" && view !== "home" && (
          <div className="page-header__actions">
            <button
              className="btn btn--icon"
              onClick={onRefresh}
              disabled={refreshing}
              aria-label={t("toolbar.refresh")}
              title={t("toolbar.refresh")}
            >
              <RefreshIcon />
            </button>
            {view === "ports" && (
              <button className="btn btn--primary" onClick={onExport} title={t("toolbar.exportTitle")}>
                <DownloadIcon />
                {t("toolbar.export")}
              </button>
            )}
          </div>
        )}
      </div>
    </header>
  );
}

/**
 * This machine's address, and one click to put it on the clipboard — it exists
 * to be typed into a phone, and typing four numbers off a screen is the part
 * that goes wrong.
 */
function LanAddress({ ip }: { ip: string }) {
  const t = useT();
  const [copied, setCopied] = useState(false);

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(ip);
    } catch {
      // The async clipboard needs a permission the webview does not always
      // grant; `execCommand` is deprecated and still never blocked.
      const box = document.createElement("textarea");
      box.value = ip;
      box.style.position = "fixed";
      box.style.opacity = "0";
      document.body.append(box);
      box.select();
      document.execCommand("copy");
      box.remove();
    }
    setCopied(true);
    setTimeout(() => setCopied(false), 1500);
  };

  return (
    <span className="toolbar__ip" title={t("lan.address")}>
      {/* An acronym, not prose — it reads the same in every locale. */}
      <span className="toolbar__ip-label">LAN IP</span>
      <span className="toolbar__ip-value">{ip}</span>
      <button
        className="btn btn--icon toolbar__copy"
        onClick={copy}
        aria-label={`${t("lan.copy")} (${ip})`}
        title={copied ? t("lan.copied") : t("lan.copy")}
      >
        {copied ? "✓" : <CopyIcon />}
      </button>
    </span>
  );
}
