import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { invoke } from "@tauri-apps/api/core";
import { CloseIcon, SearchIcon } from "../icons";
import { useT, type Key } from "../i18n";
import {
  activeContainer, hostBinding, openDockerStream, portRange,
  type Container, type DockerLogMessage, type DockerStats,
} from "../docker";

const TABS = [
  { id: "overview", label: "docker.overview" },
  { id: "logs", label: "docker.logs" },
  { id: "stats", label: "docker.stats" },
] as const satisfies { id: string; label: Key }[];

type Tab = typeof TABS[number]["id"];

export function DockerDetail({
  container, local, visible, status, error, actions, onClose, onShowPort, onDismissError,
}: {
  container: Container;
  local: boolean;
  visible: boolean;
  status: ReactNode;
  error: string | null;
  actions: ReactNode;
  onClose: () => void;
  onShowPort: (port: number) => void;
  onDismissError: () => void;
}) {
  const t = useT();
  const [tab, setTab] = useState<Tab>("overview");
  const sheet = useRef<HTMLDialogElement>(null);

  useEffect(() => {
    const dialog = sheet.current;
    dialog?.showModal();
    return () => dialog?.close();
  }, []);

  return (
    <dialog
      ref={sheet}
      className="detail docker-detail"
      aria-labelledby="docker-detail-title"
      onCancel={(event) => { event.preventDefault(); onClose(); }}
      onClick={(event) => { if (event.target === sheet.current) onClose(); }}
    >
      <div className="detail__head">
        <div className="docker-detail__heading">
          <h2 className="detail__title" id="docker-detail-title">{container.name}</h2>
          {status}
        </div>
        <button className="btn btn--icon btn--ghost" autoFocus onClick={onClose} aria-label={t("detail.close")}>
          <CloseIcon />
        </button>
      </div>
      <div className="docker-detail__tabs tabs" role="group" aria-label={t("docker.detailViews")}>
        {TABS.map(({ id, label }) => (
          <button
            key={id}
            className="tab"
            data-active={tab === id || undefined}
            aria-pressed={tab === id}
            onClick={() => setTab(id)}
          >
            {t(label)}
          </button>
        ))}
      </div>
      <div className="detail__body">
        {error && (
          <p className="banner docker-detail__error" role="alert">
            <span className="banner__text">{error}</span>
            <button className="btn btn--icon btn--ghost" onClick={onDismissError} aria-label={t("banner.dismissError")}>
              <CloseIcon />
            </button>
          </p>
        )}
        {tab === "overview" && <Overview container={container} local={local} onShowPort={onShowPort} />}
        {tab === "logs" && <ContainerLogs container={container} visible={visible} />}
        {tab === "stats" && <ContainerStats container={container} visible={visible} />}
      </div>
      <div className="detail__foot">{actions}</div>
    </dialog>
  );
}

function Overview({ container, local, onShowPort }: {
  container: Container;
  local: boolean;
  onShowPort: (port: number) => void;
}) {
  const t = useT();
  return (
    <>
      <dl className="facts">
        <dt>{t("docker.image")}</dt><dd>{container.image}</dd>
        <dt>{t("docker.id")}</dt><dd title={container.id}>{container.id.slice(0, 12)}</dd>
        <dt>{t("docker.status")}</dt><dd>{container.status}</dd>
        {container.project && <><dt>{t("docker.project")}</dt><dd>{container.project}</dd></>}
        {container.service && <><dt>{t("docker.service")}</dt><dd>{container.service}</dd></>}
      </dl>
      <h3 className="detail__section">{t("docker.publishedPorts")}</h3>
      {container.ports.length === 0 ? <p className="docker-muted">{t("docker.noPorts")}</p> : (
        <ul className="docker-bindings">
          {container.ports.map((port, index) => (
            <li key={`${hostBinding(port)}:${port.containerStart}/${port.protocol}:${index}`}>
              <code dir="ltr">
                {hostBinding(port)} {"→"} {portRange(port.containerStart, port.containerEnd)}/{port.protocol}
              </code>
              {local && activeContainer(container) && port.protocol === "tcp" && (
                <button className="btn" onClick={() => onShowPort(port.hostStart)}>
                  {t("docker.showInPorts")}
                </button>
              )}
            </li>
          ))}
        </ul>
      )}
    </>
  );
}

const LOG_LIMIT = 2000;

function ContainerLogs({ container, visible }: { container: Container; visible: boolean }) {
  const t = useT();
  const [query, setQuery] = useState("");
  const [autoScroll, setAutoScroll] = useState(true);
  const [revision, setRevision] = useState(0);
  const [lines, setLines] = useState<string[]>([]);
  const [state, setState] = useState<"loading" | "live" | "ended" | "failed">("loading");
  const [error, setError] = useState<string | null>(null);
  const box = useRef<HTMLDivElement>(null);
  const follow = activeContainer(container);

  useEffect(() => {
    if (!visible) return;
    let disposed = false;
    let pending: string[] = [];
    let timer: number | undefined;
    setLines([]);
    setState("loading");
    setError(null);

    let stream: ReturnType<typeof openDockerStream<DockerLogMessage>> | undefined;
    const start = window.setTimeout(() => {
      stream = openDockerStream<DockerLogMessage>(
        "stream_docker_logs", "logs", { id: container.id, follow },
        (event) => {
          if (disposed) return;
          if (event.kind === "ended") {
            setState(event.failed ? "failed" : "ended");
            return;
          }
          pending = pending.concat(event.lines).slice(-LOG_LIMIT);
          if (timer === undefined) {
            timer = window.setTimeout(() => {
              const batch = pending;
              pending = [];
              timer = undefined;
              setLines((old) => old.concat(batch).slice(-LOG_LIMIT));
            }, 100);
          }
        },
      );
      void stream.ready.then(
        () => { if (!disposed) setState((previous) => previous === "loading" ? "live" : previous); },
        (reason) => {
          if (disposed) return;
          setError(String(reason));
          setState("failed");
        },
      );
    }, 0);
    return () => {
      disposed = true;
      window.clearTimeout(start);
      window.clearTimeout(timer);
      stream?.close();
    };
  }, [container.id, follow, revision, visible]);

  const shown = useMemo(() => {
    const term = query.trim().toLowerCase();
    return term ? lines.filter((line) => line.toLowerCase().includes(term)) : lines;
  }, [lines, query]);

  useEffect(() => {
    if (autoScroll && box.current && window.getSelection()?.isCollapsed !== false) {
      box.current.scrollTop = box.current.scrollHeight;
    }
  }, [shown, autoScroll]);

  return (
    <div className="docker-log-panel">
      <div className="panel__head panel__head--tools">
        <div className="field">
          <SearchIcon />
          <input
            className="field__input"
            type="search"
            placeholder={t("logs.filter")}
            aria-label={t("logs.filterAria")}
            value={query}
            onChange={(event) => setQuery(event.target.value)}
          />
        </div>
        <label className="toolbar__setting">
          <input className="pick" type="checkbox" checked={autoScroll} onChange={(event) => setAutoScroll(event.target.checked)} />
          {t("logs.follow")}
        </label>
        {(state === "failed" || state === "ended" && follow) && (
          <button className="btn" onClick={() => setRevision((value) => value + 1)}>{t("docker.retry")}</button>
        )}
      </div>
      {(state === "failed" || state === "ended" && follow) && (
        <p className={state === "failed" ? "banner" : "docker-muted"} role="status">
          {error || t(state === "failed" ? "docker.logsFailed" : "docker.logsEnded")}
        </p>
      )}
      <div className="logs docker-log-output" tabIndex={0} aria-label={t("docker.logs")} ref={box}>
        {shown.length === 0 && (
          <p className="empty" role="status">
            {query.trim() && lines.length > 0 ? t("docker.noMatchingLogs")
              : state === "ended" || state === "failed" ? t("docker.noLogs")
              : t("docker.waitingLogs")}
          </p>
        )}
        {shown.map((line, index) => <div className="logline" key={index}>{line || " "}</div>)}
      </div>
    </div>
  );
}

function ContainerStats({ container, visible }: { container: Container; visible: boolean }) {
  const t = useT();
  const [stats, setStats] = useState<DockerStats | null>(null);
  const [error, setError] = useState<string | null>(null);
  const running = container.state === "running";

  useEffect(() => {
    if (!visible || !running) return;
    let disposed = false;
    setStats(null);
    setError(null);
    async function sample() {
      try {
        const next = await invoke<DockerStats | null>("docker_container_stats", { id: container.id });
        if (disposed) return;
        setStats(next);
        setError(null);
      } catch (reason) {
        if (!disposed) setError(String(reason));
      } finally {
        if (!disposed) timer = window.setTimeout(sample, 5000);
      }
    }
    let timer = window.setTimeout(sample, 0);
    return () => {
      disposed = true;
      window.clearTimeout(timer);
    };
  }, [container.id, running, visible]);

  if (!running) return <p className="empty" role="status">{t("docker.statsStopped")}</p>;
  if (!stats) return <p className="empty" role="status">{error ?? t("docker.loadingStats")}</p>;
  return (
    <>
      {error && <p className="banner" role="alert">{error}</p>}
      <dl className="docker-stats">
        <div><dt>{t("system.cpu")}</dt><dd>{stats.cpu}</dd></div>
        <div>
          <dt>{t("system.memory")}</dt>
          <dd>{stats.memory}</dd>
          {stats.memory_percent && stats.memory_percent !== "--" && <dd className="docker-muted">{stats.memory_percent}</dd>}
        </div>
      </dl>
    </>
  );
}
