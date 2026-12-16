import { useEffect, useState, type ReactNode } from "react";
import { invoke } from "@tauri-apps/api/core";
import { listen } from "@tauri-apps/api/event";
import { CpuIcon, DiskIcon, GpuIcon, MemoryIcon, PortsIcon, ArrowIcon } from "../icons";
import { useI18n } from "../i18n";
import { mb, type Panels, type SystemStats } from "../types";
import { percent, SystemActivityChart, type Series, type SeriesKey, type SystemSample } from "./SystemActivityChart";
import "./Dashboard.css";

type Overview = {
  stats: SystemStats | null;
  samples: SystemSample[];
  port_count: number | null;
};

const WINDOWS = [5, 15, 30] as const;

export default function Dashboard({ panels, visible, onPorts, onSettings }: {
  panels: Panels;
  visible: boolean;
  onPorts: () => void;
  onSettings: () => void;
}) {
  const { t, locale } = useI18n();
  const [overview, setOverview] = useState<Overview | null>(null);
  const [failed, setFailed] = useState(false);
  const [minutes, setMinutes] = useState<number>(WINDOWS[0]);
  const [selected, setSelected] = useState<SeriesKey[]>(["cpu", "memory"]);

  useEffect(() => {
    if (!visible) return;
    let disposed = false;
    let reading = false;
    let dirty = false;
    async function read() {
      if (disposed) return;
      if (reading) {
        dirty = true;
        return;
      }
      reading = true;
      try {
        const snapshot = await invoke<Overview>("get_system_overview");
        if (!disposed) {
          setOverview(snapshot);
          setFailed(false);
        }
      } catch {
        if (!disposed) setFailed(true);
      } finally {
        reading = false;
        if (dirty && !disposed) {
          dirty = false;
          void read();
        }
      }
    }

    const unlisten = listen("system-sampled", read);
    void unlisten.then(read, read);
    return () => {
      disposed = true;
      void unlisten.then((un) => un()).catch(() => {});
    };
  }, [visible]);

  const stats = overview?.stats;
  const history = overview?.samples ?? [];
  const latest = history[history.length - 1];
  const samples = latest ? history.filter(({ at }) => at >= latest.at - minutes * 60_000) : [];
  const showGpu = panels.system && panels.gpu && (stats?.gpu != null || samples.some(({ gpu }) => gpu !== null));
  const showCpu = panels.system && panels.cpu;
  const showMemory = panels.system && panels.memory;
  const showDisk = panels.system && panels.disk && (stats == null || stats.disk_total > 0);
  const series: Series[] = [];
  if (showCpu) series.push({ id: "cpu", label: t("system.cpu") });
  if (showMemory) series.push({ id: "memory", label: t("system.memory") });
  if (showGpu) series.push({ id: "gpu", label: t("system.gpu") });
  const active = series.filter(({ id }) => selected.includes(id));
  const activeSeries = active.length ? active : series.slice(0, 1);
  const storage = stats?.disk_total ? percent(stats.disk_used * 100 / stats.disk_total) : null;
  const portsCount = overview?.port_count;
  const updated = latest && new Intl.DateTimeFormat(locale, {
    hour: "2-digit", minute: "2-digit", second: "2-digit",
  }).format(latest.at);

  function peak(key: SeriesKey) {
    const values = samples.flatMap((sample) => sample[key] ?? []);
    return values.length ? t("home.peak", { value: `${percent(Math.max(...values))}%`, n: minutes }) : null;
  }

  function toggle(id: SeriesKey) {
    const visible = activeSeries.map((entry) => entry.id);
    if (!visible.includes(id)) setSelected([...visible, id]);
    else if (visible.length > 1) setSelected(visible.filter((entry) => entry !== id));
  }

  return (
    <div className="home-dashboard">
      <section className="home-metrics" aria-label={t("home.summary")}>
        {showCpu && <Metric metric="cpu" icon={<CpuIcon />} label={t("system.cpu")} value={formatPercent(latest?.cpu)} meta={peak("cpu")} />}
        {showMemory && (
          <Metric
            metric="memory" icon={<MemoryIcon />} label={t("system.memory")}
            value={formatPercent(latest?.memory)}
            meta={stats?.memory_total ? `${mb(stats.memory_used)} / ${mb(stats.memory_total)}` : null}
          />
        )}
        {showGpu && <Metric metric="gpu" icon={<GpuIcon />} label={t("system.gpu")} value={formatPercent(latest?.gpu)} meta={peak("gpu")} />}
        {showDisk && (
          <Metric
            metric="disk" icon={<DiskIcon />} label={t("system.disk")}
            value={formatPercent(storage)}
            meta={stats?.disk_total ? `${mb(stats.disk_used)} / ${mb(stats.disk_total)}` : null}
          />
        )}
        <button className="home-metric home-metric--link" data-metric="ports" onClick={onPorts}>
          <span className="home-metric__head">
            <span className="home-metric__icon"><PortsIcon /></span>
            {t("nav.ports")}
            <span className="home-metric__arrow"><ArrowIcon /></span>
          </span>
          <strong className="home-metric__value">{portsCount ?? "—"}</strong>
          <span className="home-metric__meta">{t("home.viewPorts")}</span>
        </button>
      </section>

      {series.length > 0 ? (
        <section className="home-activity" aria-labelledby="home-activity-title">
          <header className="home-activity__head">
            <div>
              <h2 id="home-activity-title">{t("home.activity")}</h2>
              <p>{t("home.chartSubtitle")}</p>
            </div>
            <div className="home-ranges" role="group" aria-label={t("home.range")}>
              {WINDOWS.map((range) => (
                <button key={range} aria-pressed={range === minutes} onClick={() => setMinutes(range)}>
                  {t("home.minutes", { n: range })}
                </button>
              ))}
            </div>
          </header>
          <div className="home-activity__body">
            <div className="home-series" role="group" aria-label={t("home.metrics")}>
              {series.map(({ id, label }) => (
                <button key={id} data-metric={id} aria-pressed={activeSeries.some((entry) => entry.id === id)} onClick={() => toggle(id)}>
                  <span aria-hidden="true" />
                  {label}
                </button>
              ))}
            </div>
            <SystemActivityChart
              samples={samples}
              series={activeSeries}
              locale={locale}
              label={t("home.activity")}
              empty={t(failed ? "home.unavailable" : "home.collecting")}
            />
          </div>
          <footer className="home-activity__foot">
            {failed ? t("home.unavailable") : updated ? (
              <><span className="dot dot--live" aria-hidden="true" />{t("home.updated", { time: updated })}</>
            ) : t("home.collecting")}
          </footer>
        </section>
      ) : !showDisk && (
        <div className="empty empty--surface">
          {t("home.hidden")}
          <button className="btn" onClick={onSettings}>{t("nav.settings")}</button>
        </div>
      )}
    </div>
  );
}

const formatPercent = (value: number | null | undefined) => value == null ? "—" : `${percent(value)}%`;

function Metric({ metric, icon, label, value, meta }: {
  metric: string;
  icon: ReactNode;
  label: string;
  value: string;
  meta: string | null;
}) {
  return (
    <article className="home-metric" data-metric={metric} aria-label={label}>
      <span className="home-metric__head">
        <span className="home-metric__icon">{icon}</span>
        {label}
      </span>
      <strong className="home-metric__value">{value}</strong>
      {meta && <span className="home-metric__meta">{meta}</span>}
    </article>
  );
}
