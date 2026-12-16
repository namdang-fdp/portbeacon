import { useEffect, useRef, useState } from "react";
import { Channel, invoke } from "@tauri-apps/api/core";
import { listen } from "@tauri-apps/api/event";

export type DockerPort = {
  host: string;
  hostStart: number;
  hostEnd: number;
  containerStart: number;
  containerEnd: number;
  protocol: string;
};

export type Container = {
  id: string;
  name: string;
  image: string;
  state: string;
  status: string;
  project: string;
  service: string;
  ports: DockerPort[];
};

export type DockerSnapshot = { local: boolean; containers: Container[] };
export type DockerAction = "start" | "stop" | "restart" | "resume" | "remove";
export type DockerTarget = { port: number; containerId?: string };
export type DockerStats = { cpu: string; memory: string; memory_percent: string };
export type DockerLogMessage = { kind: "lines"; lines: string[] } | { kind: "ended"; failed: boolean };
type DockerEvent = { kind: "changed" | "ended" };

export const activeContainer = (container: Container) =>
  ["running", "paused", "restarting"].includes(container.state);

export function publishesTcp(container: Container, port: number) {
  return activeContainer(container) && container.ports.some(
    (binding) => binding.protocol === "tcp" && port >= binding.hostStart && port <= binding.hostEnd,
  );
}

/** Docker can publish a port via NAT or a root-owned proxy that lsof cannot see. */
export function unlistedDockerPorts(snapshot: DockerSnapshot | null, observed: ReadonlySet<number>) {
  if (!snapshot?.local) return [];
  const result: { container: Container; start: number; end: number }[] = [];
  for (const container of snapshot.containers.filter(activeContainer)) {
    const seen = new Set<string>();
    for (const binding of container.ports) {
      const { hostStart: start, hostEnd: end } = binding;
      const key = `${start}:${end}`;
      if (binding.protocol !== "tcp" || seen.has(key)) continue;
      seen.add(key);
      const count = start === end ? Number(observed.has(start))
        : [...observed].filter((port) => port >= start && port <= end).length;
      if (count < end - start + 1) result.push({ container, start, end });
    }
  }
  return result.sort((a, b) => a.start - b.start || a.container.name.localeCompare(b.container.name));
}

export const portRange = (first: number, last: number) =>
  first === last ? String(first) : `${first}–${last}`;

export function hostBinding(binding: DockerPort) {
  const host = binding.host.includes(":") ? `[${binding.host}]` : binding.host;
  return `${host || "*"}:${portRange(binding.hostStart, binding.hostEnd)}`;
}

/** Numeric callback IDs make a delayed cleanup specific to its own stream. */
export function openDockerStream<T>(
  command: string,
  argument: string,
  payload: Record<string, unknown>,
  onMessage: (message: T) => void,
) {
  const channel = new Channel<T>(onMessage);
  const ready = invoke<void>(command, { ...payload, [argument]: channel });
  return {
    ready,
    close: () => {
      channel.onmessage = () => {};
      void ready.then(
        () => invoke("stop_docker_stream", { channelId: channel.id }),
        () => {},
      ).catch(() => {});
    },
  };
}

/** Closing to the native tray does not always change document visibility. */
export function useWindowVisible() {
  const [visible, setVisible] = useState(!document.hidden);
  useEffect(() => {
    let active = true;
    const update = () => setVisible(!document.hidden);
    document.addEventListener("visibilitychange", update);
    const unlisten = listen<boolean>("docker-window-visibility", (event) => {
      if (active) setVisible(event.payload);
    });
    return () => {
      active = false;
      document.removeEventListener("visibilitychange", update);
      void unlisten.then((un) => un()).catch(() => {});
    };
  }, []);
  return visible;
}

/** One subscription for both Ports and Docker. A burst of Docker events
 * queues one snapshot, including a follow-up if an earlier read is in flight. */
export function useDocker(active: boolean) {
  const [snapshot, setSnapshot] = useState<DockerSnapshot | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);
  const refreshRef = useRef<() => void>(() => {});

  useEffect(() => {
    if (!active) return;
    let disposed = false;
    let reading = false;
    let dirty = false;
    let retryDelay = 2000;
    let refreshTimer: number | undefined;
    let retryTimer: number | undefined;
    let stream: ReturnType<typeof openDockerStream<DockerEvent>> | undefined;

    function refresh() {
      if (disposed) return;
      if (reading) {
        dirty = true;
        return;
      }
      reading = true;
      setLoading(true);
      void invoke<DockerSnapshot>("list_docker_containers")
        .then((data) => {
          if (disposed) return;
          setSnapshot(data);
          setError(null);
        })
        .catch((reason) => {
          if (!disposed) setError(String(reason));
        })
        .finally(() => {
          reading = false;
          if (disposed) return;
          if (dirty) {
            dirty = false;
            refresh();
          } else {
            setLoading(false);
          }
        });
    }

    function queueRefresh() {
      if (refreshTimer !== undefined) return;
      refreshTimer = window.setTimeout(() => {
        refreshTimer = undefined;
        refresh();
      }, 250);
    }

    function reconnect() {
      if (disposed || retryTimer !== undefined) return;
      retryTimer = window.setTimeout(() => {
        retryTimer = undefined;
        retryDelay = Math.min(retryDelay * 2, 30_000);
        connect();
      }, retryDelay);
    }

    function connect() {
      stream?.close();
      stream = openDockerStream<DockerEvent>("watch_docker_events", "events", {}, (event) => {
        if (disposed) return;
        if (event.kind === "changed") {
          retryDelay = 2000;
          queueRefresh();
        } else {
          queueRefresh();
          reconnect();
        }
      });
      void stream.ready.catch(reconnect);
      refresh();
    }

    refreshRef.current = refresh;
    const startTimer = window.setTimeout(connect, 0);
    return () => {
      disposed = true;
      refreshRef.current = () => {};
      window.clearTimeout(startTimer);
      window.clearTimeout(refreshTimer);
      window.clearTimeout(retryTimer);
      stream?.close();
    };
  }, [active]);

  return { snapshot, error, loading, refresh: () => refreshRef.current() };
}
