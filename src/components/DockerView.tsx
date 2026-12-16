import { useMemo, useRef, useState } from "react";
import { invoke } from "@tauri-apps/api/core";
import type { Ask } from "../Confirm";
import { ChevronIcon, CloseIcon, DevicesIcon, SearchIcon } from "../icons";
import { useT, type Key } from "../i18n";
import { useShortcuts } from "../hooks/useShortcuts";
import {
  activeContainer, portRange, publishesTcp,
  type Container, type DockerAction, type DockerSnapshot, type DockerTarget,
} from "../docker";
import { DockerDetail } from "./DockerDetail";
import "./DockerView.css";

type StateFilter = "running" | "stopped" | "all";

const FILTERS = [
  { id: "running", label: "docker.running" },
  { id: "stopped", label: "docker.stopped" },
  { id: "all", label: "history.all" },
] satisfies { id: StateFilter; label: Key }[];

const STATUS_LABELS: Record<string, Key> = {
  running: "docker.running",
  created: "docker.created",
  exited: "docker.stopped",
  paused: "docker.paused",
  restarting: "docker.restarting",
  removing: "docker.removing",
  dead: "docker.dead",
};

const ACTION_LABELS: Record<DockerAction, Key> = {
  start: "device.start",
  stop: "device.stop",
  restart: "device.restart",
  resume: "docker.resume",
  remove: "device.remove",
};

type Group = { project: string; containers: Container[] };

function groupContainers(items: Container[]): Group[] {
  const groups = new Map<string, Group>();
  for (const item of items) {
    const group = groups.get(item.project);
    if (group) group.containers.push(item);
    else groups.set(item.project, { project: item.project, containers: [item] });
  }
  for (const group of groups.values()) {
    group.containers.sort((a, b) =>
      Number(activeContainer(b)) - Number(activeContainer(a)) || a.name.localeCompare(b.name),
    );
  }
  return [...groups.values()].sort((a, b) =>
    Number(!a.project) - Number(!b.project) || a.project.localeCompare(b.project),
  );
}

export function ContainerStatus({ container }: { container: Container }) {
  const t = useT();
  const label = STATUS_LABELS[container.state];
  return (
    <span className="docker-status" data-state={container.state} title={container.status}>
      <span className="dot" aria-hidden="true" />
      {label ? t(label) : container.state}
    </span>
  );
}

function primaryAction(container: Container): DockerAction | null {
  switch (container.state) {
    case "running": return "stop";
    case "paused": return "resume";
    case "created":
    case "exited": return "start";
    default: return null;
  }
}

export function DockerView({
  snapshot, loading, error, target, visible, refresh, ask, onShowPort,
}: {
  snapshot: DockerSnapshot | null;
  loading: boolean;
  error: string | null;
  target: DockerTarget | null;
  visible: boolean;
  refresh: () => void;
  ask: (request: Ask) => Promise<boolean>;
  onShowPort: (port: number) => void;
}) {
  const t = useT();
  const [query, setQuery] = useState(target ? String(target.port) : "");
  const [filter, setFilter] = useState<StateFilter>("running");
  const [linkedPort, setLinkedPort] = useState(target?.port ?? null);
  const [detailId, setDetailId] = useState<string | null>(target?.containerId ?? null);
  const [openLinked, setOpenLinked] = useState(target !== null);
  const [busy, setBusy] = useState<string | null>(null);
  const working = useRef(false);
  const search = useRef<HTMLInputElement>(null);
  const [actionError, setActionError] = useState<string | null>(null);

  useShortcuts({
    "mod+k": () => search.current?.select(),
    "mod+f": () => search.current?.select(),
  });

  const containers = snapshot?.containers;
  const { groups, matched } = useMemo(() => {
    const value = query.trim().toLowerCase();
    const shown = (containers ?? []).filter((container) => {
      if (linkedPort !== null) return publishesTcp(container, linkedPort);
      if (filter === "running" && container.state !== "running") return false;
      if (filter === "stopped" && activeContainer(container)) return false;
      const port = Number(value.replace(/^:/, ""));
      const hasPort = port > 0 && container.ports.some((binding) =>
        (port >= binding.hostStart && port <= binding.hostEnd) ||
        (port >= binding.containerStart && port <= binding.containerEnd),
      );
      return hasPort || [container.name, container.image, container.project, container.service, container.id]
        .some((part) => part.toLowerCase().includes(value));
    });
    return { groups: groupContainers(shown), matched: shown };
  }, [containers, query, filter, linkedPort]);

  const selected = containers?.find((container) => container.id === detailId)
    ?? (detailId === null && openLinked && matched.length === 1 ? matched[0] : undefined);

  function closeDetail() {
    setOpenLinked(false);
    setDetailId(null);
  }

  function editQuery(value: string) {
    setOpenLinked(false);
    setLinkedPort(null);
    setQuery(value);
  }

  function chooseFilter(next: StateFilter) {
    setOpenLinked(false);
    setLinkedPort(null);
    setFilter(next);
  }

  async function act(container: Container, action: DockerAction) {
    if (working.current) return;
    working.current = true;
    setBusy(container.id);
    setActionError(null);
    try {
      if (action === "remove" && !(await ask({
        title: t("docker.removeTitle", { name: container.name }),
        confirmLabel: t("device.remove"),
        lines: [{ primary: container.name, secondary: container.image }],
        warning: t("device.removeWarning"),
      }))) return;
      await invoke("docker_container_action", { id: container.id, action });
      if (action === "remove" && selected?.id === container.id) closeDetail();
    } catch (failure) {
      setActionError(String(failure));
    } finally {
      refresh();
      working.current = false;
      setBusy(null);
    }
  }

  const detailActions = selected && (
    <>
      {selected.state === "running" && (
        <button className="btn" disabled={busy !== null || error !== null} onClick={() => act(selected, "restart")}>
          {t("device.restart")}
        </button>
      )}
      <ActionButton container={selected} busy={busy} disabled={error !== null} onAction={act} />
      <button className="btn btn--danger" disabled={busy !== null || error !== null} onClick={() => act(selected, "remove")}>
        {t("device.remove")}
      </button>
    </>
  );

  return (
    <section className="docker-view" aria-label={t("docker.containers")}>
      <div className="panel__head panel__head--tools docker-toolbar">
        <div className="tabs" role="group" aria-label={t("docker.filterState")}>
          {FILTERS.map(({ id, label }) => (
            <button
              key={id}
              className="tab"
              data-active={linkedPort === null && filter === id || undefined}
              aria-pressed={linkedPort === null && filter === id}
              onClick={() => chooseFilter(id)}
            >
              {t(label)}
            </button>
          ))}
        </div>
        <div className="field">
          <SearchIcon />
          <input
            ref={search}
            className="field__input"
            type="search"
            value={query}
            placeholder={t("docker.search")}
            aria-label={t("docker.searchAria")}
            onChange={(event) => editQuery(event.target.value)}
          />
          <kbd className="field__kbd">{/Mac/.test(navigator.platform) ? "⌘ K" : "Ctrl K"}</kbd>
        </div>
        {snapshot && (
          <span className="panel__count">{t("docker.results", { shown: matched.length, total: containers?.length ?? 0 })}</span>
        )}
      </div>

      {error && <DockerError title={t("docker.unavailable")} detail={error} retry={refresh} />}
      {actionError && !selected && <DockerError title={t("docker.actionFailed")} detail={actionError} dismiss={() => setActionError(null)} />}

      {groups.length > 0 ? (
        <div className="data-list">
          <div className="docker-grid docker-grid--head" aria-hidden="true">
            <span>{t("docker.container")}</span>
            <span className="docker-col-image">{t("docker.image")}</span>
            <span>{t("docker.status")}</span>
            <span className="docker-col-ports">{t("docker.ports")}</span>
            <span />
          </div>
          {groups.map((group) => (
            <details className="docker-group" key={group.project} open>
              <summary className="docker-group__head">
                <ChevronIcon />
                <span>{group.project || t("docker.standalone")}</span>
                <span className="docker-group__count">{group.containers.length}</span>
              </summary>
              <ul className="docker-group__rows">
                {group.containers.map((container) => (
                  <ContainerRow
                    key={container.id}
                    container={container}
                    busy={busy}
                    disabled={error !== null}
                    onOpen={() => {
                      setActionError(null);
                      setDetailId(container.id);
                    }}
                    onAction={act}
                  />
                ))}
              </ul>
            </details>
          ))}
        </div>
      ) : !error && (
        <div className="empty empty--surface" role="status">
          <span className="empty__icon">{query ? <SearchIcon /> : <DevicesIcon />}</span>
          {!snapshot || loading ? t("docker.loading")
            : containers?.length === 0 ? t("docker.empty")
            : t("docker.emptyFilter")}
          {snapshot && !loading && filter !== "all" && !query && (
            <button className="btn" onClick={() => chooseFilter("all")}>{t("docker.showAll")}</button>
          )}
        </div>
      )}

      {selected && (
        <DockerDetail
          key={selected.id}
          container={selected}
          local={snapshot?.local === true}
          visible={visible}
          status={<ContainerStatus container={selected} />}
          error={actionError}
          actions={detailActions}
          onClose={closeDetail}
          onShowPort={onShowPort}
          onDismissError={() => setActionError(null)}
        />
      )}
    </section>
  );
}

function ContainerRow({
  container, busy, disabled, onOpen, onAction,
}: {
  container: Container;
  busy: string | null;
  disabled: boolean;
  onOpen: () => void;
  onAction: (container: Container, action: DockerAction) => void;
}) {
  const ports = [...new Set(container.ports.map((port) => portRange(port.hostStart, port.hostEnd)))].join(", ");
  return (
    <li className="docker-grid docker-grid--row">
      <button className="docker-name" onClick={onOpen} aria-haspopup="dialog">
        <DevicesIcon />
        <span>
          <strong title={container.name}>{container.name}</strong>
          <small>{container.service || container.image}</small>
        </span>
      </button>
      <span className="docker-ellipsis docker-col-image" title={container.image}>{container.image}</span>
      <ContainerStatus container={container} />
      <span className="docker-col-ports docker-ellipsis docker-host-ports" title={ports}>{ports || "—"}</span>
      <ActionButton container={container} busy={busy} disabled={disabled} onAction={onAction} />
    </li>
  );
}

function ActionButton({
  container, busy, disabled, onAction,
}: {
  container: Container;
  busy: string | null;
  disabled: boolean;
  onAction: (container: Container, action: DockerAction) => void;
}) {
  const t = useT();
  const action = primaryAction(container);
  return action && (
    <button
      className="btn docker-action"
      disabled={disabled || busy !== null}
      aria-busy={busy === container.id}
      onClick={() => onAction(container, action)}
    >
      {t(ACTION_LABELS[action])}
    </button>
  );
}

export function DockerError({ title, detail, retry, dismiss }: {
  title: string;
  detail: string;
  retry?: () => void;
  dismiss?: () => void;
}) {
  const t = useT();
  return (
    <div className="banner docker-error" role="alert">
      <span className="banner__text">
        <strong>{title}</strong>
        <span>{detail}</span>
      </span>
      {retry && <button className="btn" onClick={retry}>{t("docker.retry")}</button>}
      {dismiss && (
        <button className="btn btn--icon btn--ghost" onClick={dismiss} aria-label={t("banner.dismissError")}>
          <CloseIcon />
        </button>
      )}
    </div>
  );
}
